package main

import (
	"fmt"
	"math/bits"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// The lower two supports must be below the odd radix. Only these rows
// can ever need a parity query. The high digit has a stricter FP32 cap.
const oddBase = 257

type oddRadix struct{ low, middle int }

var fixedOdd = oddRadix{oddBase, oddBase}

// For fixed row positions, maximize the smaller of b-W0 and c-W1.
// For each target gap choose the two smallest admissible odd spacings.
// Any larger pair needs at least as much room. Reserve 512 for rounding
// in an intermediate b*q when multiplication and subtraction are separate.
func widestOdd(x, y, z int) oddRadix {
	var best oddRadix
	lo, hi := 1, 511
	for lo <= hi {
		gap := (lo + hi) / 2
		b, c := max(129, x+gap)|1, max(129, y+gap)|1
		if b > 511 || c > 511 || x+b*(y+c*z) > (1<<24)-512 {
			hi = gap - 1
		} else {
			best = oddRadix{b, c}
			lo = gap + 1
		}
	}
	return best
}

type parityPlan struct {
	left, extra          []float32
	height, words, split int
	weight               []int
	radix                []oddRadix
	extraRow             []int // 0 for an admitted triple, one-based for a split
	rows                 []uint64
	cols                 [benchpair.Changes][]uint64
}

type parityStats struct {
	rescans, suspect, queries, corrected int
	restart                              bool
}

func (r *rowData) parityPlan(fit bool) *parityPlan {
	h, words := (r.m+2)/3, (r.k+63)/64
	p := &parityPlan{height: h, words: words, weight: make([]int, 3*h), extraRow: make([]int, h),
		rows: make([]uint64, 2*h*words), radix: make([]oddRadix, h)}
	for i := range r.m {
		for k, v := range r.a[i*r.k:][:r.k] {
			if v == 0 {
				continue
			}
			p.weight[i]++
			if i < 2*h {
				p.rows[i*words+k/64] |= uint64(1) << (k % 64)
			}
		}
	}
	for j, b := range r.b {
		p.cols[j] = make([]uint64, r.n*words)
		for k := range r.k {
			for col, v := range b[k*r.n:][:r.n] {
				if v != 0 {
					p.cols[j][col*words+k/64] |= uint64(1) << (k % 64)
				}
			}
		}
	}
	for i := range h {
		x, y, z := p.weight[i], p.weight[i+h], p.weight[i+2*h]
		if fit {
			p.radix[i] = widestOdd(x, y, z)
		} else if x < oddBase && y < oddBase && z <= 253 {
			p.radix[i] = fixedOdd
		}
		if p.radix[i].low == 0 {
			p.split++
			p.extraRow[i] = p.split
		}
	}
	// Append the unpaired high rows to the same GEMM. Each remaining
	// low/middle pair uses the established 4096 spacing (K <= 2047).
	p.left = make([]float32, (h+p.split)*r.k)
	if p.split != 0 {
		p.extra = make([]float32, (h+p.split)*r.n)
	}
	for i := range r.m {
		group, digit := i%h, i/h
		q := p.radix[group]
		row, factor := group, [3]int{1, q.low, q.low * q.middle}[digit]
		if extra := p.extraRow[group]; extra != 0 {
			if digit == 2 {
				row = h + extra - 1
			}
			factor = [3]int{1, 4096, 1}[digit]
		}
		for k, v := range r.a[i*r.k:][:r.k] {
			p.left[row*r.k+k] += float32(factor * int(v))
		}
	}
	return p
}

func oddAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func oddSign(x int) int {
	if x < 0 {
		return -1
	}
	return 1
}

// The only two possible signed representatives differ by an odd number.
// An overlap of the nonzero masks gives the missing parity bit.
func oddDigit(z, weight, base int, a, b []uint64, counts *parityStats) int {
	x := z % base
	if x > base/2 {
		x -= base
	}
	if x < -base/2 {
		x += base
	}
	if oddAbs(x)+weight < base {
		return x
	}
	counts.queries++
	var v uint64
	for k, y := range a {
		v ^= y & b[k]
	}
	if bits.OnesCount64(v)&1 != x&1 {
		counts.corrected++
		if x < 0 {
			return x + base
		}
		return x - base
	}
	return x
}

// The temporary results are an exact expansion, even if a non-fused
// reciprocal produced a different integer quotient. Re-evaluate BOTH
// residues from low to high after any failure.
func (p *parityPlan) repairRow(lo, mid, hi []float32, i, j int, counts *parityStats) {
	counts.rescans++
	w, h := p.words, p.height
	q := p.radix[i]
	lower, middle := p.weight[i], p.weight[i+h]
	a, b := p.rows[i*w:][:w], p.rows[(i+h)*w:][:w]
	for col := range hi {
		x, y := int(lo[col]), int(mid[col])
		if oddAbs(x)+lower < q.low && oddAbs(y)+middle < q.middle {
			continue
		}
		counts.suspect++
		z := x + q.low*(y+q.middle*int(hi[col]))
		mask := p.cols[j][col*w:][:w]
		x = oddDigit(z, lower, q.low, a, mask, counts)
		z = (z - x) / q.low
		y = oddDigit(z, middle, q.middle, b, mask, counts)
		lo[col], mid[col], hi[col] = float32(x), float32(y), float32((z-y)/q.middle)
	}
}

var parityMethods func(*rowData) []single.Method

func parityCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{224, 288, 320, 352} {
			out = append(out, rectCase{fmt.Sprintf("parity-%d%s", k, tag), 384, k, 384, []uint64{40553, 41553, 42553}[i]})
		}
		for _, k := range []int{288, 320} {
			out = append(out, rectCase{fmt.Sprintf("large-%d%s", k, tag), 1536, k, 1536, []uint64{43553, 44553, 45553}[i]})
		}
	}
	return out
}

func parityJobs() []benchpair.Job {
	if parityMethods == nil || single.BLASSequence == nil {
		panic("-parity needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range parityCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "parity", M: c.m, K: c.k, N: c.n,
			Methods: func() []single.Method { return parityMethods(drawRows(c)) }})
	}
	return jobs
}
