package main

import (
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmt"
)

// A three-row group uses an odd base on both boundaries. The same
// lower-two-panel Gram matrix works even with a different base per group.
type energyPlan struct {
	h, k, n int
	base    []int
	left    []float32
	gramA   []int32
	gramB   [benchpair.Changes][]int32
	// XOR of nonzero row/column labels at each inner position.
	rowLabels []uint32
	colLabels [benchpair.Changes][]uint32
}

type energyStats struct {
	expected, initial, missing          int64
	recentered, probes, changed, rounds int
	restart                             bool
}

func (r *rowData) energyPlan() *energyPlan {
	if r.m < 1 || r.m > 3072 || r.n < 1 || r.n > 3072 || r.k < 1 || r.k > 2047 {
		panic("energy shape")
	}
	h := (r.m + 2) / 3
	count := r.k * (r.k + 1) / 2
	p := &energyPlan{h: h, k: r.k, n: r.n, base: make([]int, h), left: make([]float32, h*r.k), gramA: make([]int32, count), rowLabels: make([]uint32, 2*r.k)}
	for j := range p.gramB {
		p.gramB[j] = make([]int32, count)
		p.colLabels[j] = make([]uint32, r.k)
	}
	return p
}

func (p *energyPlan) pack(r *rowData) {
	h, k := p.h, p.k
	clear(p.rowLabels)
	for i := range h {
		var weight [3]int
		for d := range 3 {
			row := i + d*h
			if row >= r.m {
				break
			}
			for u, x := range r.a[row*k:][:k] {
				if x != 0 {
					weight[d]++
					if d < 2 {
						p.rowLabels[d*k+u] ^= uint32(i + 1)
					}
				}
			}
		}
		b := energyBase(weight[0], weight[1], weight[2])
		p.base[i] = b
		dst := p.left[i*k:][:k]
		for u := range k {
			x := int(r.a[i*k+u])
			if i+h < r.m {
				x += b * int(r.a[(i+h)*k+u])
			}
			if i+2*h < r.m {
				x += b * b * int(r.a[(i+2*h)*k+u])
			}
			dst[u] = float32(x)
		}
	}
}

func (p *energyPlan) labels(b []int8, j int) {
	for k := range p.k {
		var x uint32
		for col, v := range b[k*p.n:][:p.n] {
			if v != 0 {
				x ^= uint32(col + 1)
			}
		}
		p.colLabels[j][k] = x
	}
}

// XOR labels locate a single odd discrepancy, and may suggest a wrong
// cell when several discrepancies collide. No label can authorize an
// answer. Only the remaining exact squared-norm deficit can do so.
type energyRepair struct {
	row, col []uint32
}

func (p *energyPlan) scratchRepair() energyRepair {
	return energyRepair{make([]uint32, 2*p.h), make([]uint32, 2*p.n)}
}

func (s energyRepair) locate(p *energyPlan, r *rowData, j int, dst []float32) {
	clear(s.row)
	clear(s.col)
	h, k, n := p.h, p.k, p.n
	for d := range 2 {
		rows, cols := s.row[d*h:][:h], s.col[d*n:][:n]
		for i := range h {
			row := d*h + i
			if row >= r.m {
				continue
			}
			var v uint32
			for u, x := range r.a[row*k:][:k] {
				v ^= p.colLabels[j][u] & uint32(-int(x&1))
			}
			for c, x := range dst[row*n:][:n] {
				mask := uint32(-(int(x) & 1))
				v ^= uint32(c+1) & mask
				cols[c] ^= uint32(i+1) & mask
			}
			rows[i] = v
		}
		for u := range k {
			label := p.rowLabels[d*k+u]
			for c, x := range r.b[j][u*n:][:n] {
				cols[c] ^= label & uint32(-int(x&1))
			}
		}
	}
}

func (s energyRepair) probe(p *energyPlan, r *rowData, j int, dst []float32, i, c int, st *energyStats) {
	st.probes++
	h, k, n := p.h, p.k, p.n
	loc := i*n + c
	x, y, z := int(dst[loc]), int(dst[loc+h*n]), int(dst[loc+2*h*n])
	a, b := 0, 0
	for u, t := range r.a[i*k:][:k] {
		v := int(r.b[j][u*n+c])
		a += int(t) * v
		if i+h < r.m {
			b += int(r.a[(i+h)*k+u]) * v
		}
	}
	delta := int64(a*a + b*b - x*x - y*y)
	if delta < 0 || delta > st.missing {
		panic("invalid squared-norm deficit")
	}
	if delta == 0 {
		return
	}
	st.changed++
	st.missing -= delta
	for d, diff := range [2]int{x - a, y - b} {
		if diff&1 != 0 {
			s.row[d*h+i] ^= uint32(c + 1)
			s.col[d*n+c] ^= uint32(i + 1)
		}
	}
	radix := p.base[i]
	// The exact packed product is unchanged. Once both lower values
	// are known, the high value follows without a third dot product.
	z += ((x-a)/radix + (y - b)) / radix
	dst[loc], dst[loc+h*n], dst[loc+2*h*n] = float32(a), float32(b), float32(z)
}

func (s energyRepair) repair(p *energyPlan, r *rowData, j int, dst []float32, st *energyStats) {
	s.locate(p, r, j, dst)
	for range 4 {
		before := st.missing
		st.rounds++
		for i, v := range s.row {
			if v > 0 && v <= uint32(p.n) {
				s.probe(p, r, j, dst, i%p.h, int(v)-1, st)
				if st.missing == 0 {
					return
				}
			}
		}
		for c, v := range s.col {
			if v > 0 && v <= uint32(p.h) {
				s.probe(p, r, j, dst, int(v)-1, c%p.n, st)
				if st.missing == 0 {
					return
				}
			}
		}
		if st.missing == before {
			return
		}
	}
}

var energyMethods func(*rowData) []single.Method

func energyCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{512, 768} {
			out = append(out, rectCase{fmt.Sprintf("energy-%d%s", k, tag), 384, k, 384, []uint64{46553, 47553, 48553}[i]})
		}
		for _, k := range []int{512, 640, 768, 1024} {
			out = append(out, rectCase{fmt.Sprintf("broad-%d%s", k, tag), 1536, k, 1536, []uint64{49553, 50553, 51553}[i]})
		}
	}
	return out
}

func energyJobs() []benchpair.Job {
	if energyMethods == nil || single.BLASSequence == nil {
		panic("-energy needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range energyCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "energy", M: c.m, K: c.k, N: c.n,
			Methods: func() []single.Method { return energyMethods(drawRows(c)) }})
	}
	return jobs
}
