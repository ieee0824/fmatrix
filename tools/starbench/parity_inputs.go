package main

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
	"unsafe"
)

type paritySpec struct {
	k    int
	base int64
}

func (s paritySpec) group() string { return fmt.Sprintf("q%d", s.base) }
func (s paritySpec) name() string  { return fmt.Sprintf("%s-%04d", s.group(), 1<<s.k) }
func parityCases() []paritySpec {
	var out []paritySpec
	for k := 4; k <= 12; k++ {
		out = append(out, paritySpec{k, 2})
		if k == 5 || k == 8 || k == 9 || k == 10 || k == 12 {
			out = append(out, paritySpec{k, 3})
		}
		if k == 6 || k == 9 || k == 10 {
			out = append(out, paritySpec{k, 4})
		}
		if k == 6 || k == 8 {
			out = append(out, paritySpec{k, 257})
		}
	}
	return out
}

type parityTruth struct {
	rows, cols []labelScale
	d          int64
}

func (s paritySpec) input() (hiddenInput, parityTruth) {
	n := 1 << s.k
	r := rand.New(rand.NewPCG(210, uint64(n)))
	y, x := r.Perm(n), r.Perm(n)
	a := make([]int64, n*n)
	v := parityTruth{make([]labelScale, n), make([]labelScale, n), s.base - 1}
	weight := make([]int, n)
	for i := range n {
		weight[i] = bits.OnesCount(uint(i))
		u, w := 1+r.Int64N(7), 1+r.Int64N(7)
		if i%3 == 0 {
			u = -u
		}
		if i%5 == 1 {
			w = -w
		}
		v.rows[i], v.cols[i] = labelScale{y[i], u}, labelScale{x[i], w}
	}
	// The closed form for each entry is independent of the staged
	// algorithms and of all inferred labels. Verify the FP64 bound
	// before every product, including when the base exceeds one byte.
	powers := make([]int64, (s.k+1)/2+1)
	powers[0] = 1
	for i := 1; i < len(powers); i++ {
		if powers[i-1] > (1<<53)/s.base {
			panic("power")
		}
		powers[i] = s.base * powers[i-1]
	}
	var peak int64
	for i, f := range v.rows {
		var sum int64
		for j, g := range v.cols {
			p := powers[weight[i]/2+(weight[j]+1)/2-weight[i&j]]
			scale := f.scale * g.scale
			if p > ((1<<53)-sum)/max(scale, -scale) {
				panic("dot product")
			}
			z := p * scale
			a[f.row*n+g.row] = z
			sum += max(z, -z)
		}
		peak = max(sum, peak)
	}
	if peak > (1<<53)/127 {
		panic("FP64 input range")
	}
	return hiddenInput{fixture{spec{group: s.group()}, n, a, true}, peak, 127}, v
}

// A supplied-label control. In ordinary binary order, choose the
// endpoint that gets the unweighted sum by counting the set bits.
// Work on one edge at a time, without storing directions or tables.
func (v parityTruth) natural() plan {
	n := len(v.rows)
	k := bits.Len(uint(n - 1))
	m := 2 * n
	if v.d != 1 {
		m += k * n / 2
	}
	bytes := uint64(unsafe.Sizeof(v)) + uint64(cap(v.rows)+cap(v.cols))*uint64(unsafe.Sizeof(labelScale{}))
	return plan{fixedWork: true, words: n, mulCount: m, addCount: k * n, bytes: bytes,
		mul: func(y, x, w []int64, width int) {
			for r := range width {
				for i, s := range v.cols {
					w[i] = x[s.row*width+r] * s.scale
				}
				for step := 1; step < n; step *= 2 {
					for base := 0; base < n; base += 2 * step {
						for i := base; i < base+step; i++ {
							hi := i + step*(1-bits.OnesCount(uint(i))%2)
							lo := hi ^ step
							b := w[hi]
							z := w[lo] + b
							w[hi] = z
							if v.d == 1 {
								w[lo] = z + b
							} else {
								w[lo] = z + v.d*b
							}
						}
					}
				}
				for i, s := range v.rows {
					y[s.row*width+r] = s.scale * w[i]
				}
			}
		}}
}

// Compute the effects of row-first GCDs with a separate min-plus
// product on the true input column scales, without a recovered plan.
// If Q=p^e, g[i] = min_j (v_p(scale[j]) + e*distance(i,j)), where
// distance counts odd-to-even moves. Triangle inequality and zero
// diagonal make this a fixed point of the same min-plus operator.
// Thus normalization shifts each directed edge exponent by g[j]-g[i].
// This check is outside timing.
func (s paritySpec) tables(v parityTruth) int {
	p, e := s.base, 1
	if p == 4 {
		p, e = 2, 2
	}
	n := len(v.cols)
	g := make([]int, n)
	for i, c := range v.cols {
		for a := c.scale; a%p == 0; a /= p {
			g[i]++
		}
	}
	for t := 1; t < n; t *= 2 {
		for i := range n {
			if i&t != 0 {
				continue
			}
			j := i + t
			cost := (1 - bits.OnesCount(uint(i))%2) * e
			g[i], g[j] = min(g[i], cost+g[j]), min(g[j], e-cost+g[i])
		}
	}
	total := 0
	for t := 1; t < n; t *= 2 {
		mask := uint(0)
		for i := range n {
			if i&t != 0 {
				continue
			}
			exponent := (1-bits.OnesCount(uint(i))%2)*e + g[i+t] - g[i]
			if exponent < 0 || exponent > e {
				panic("edge outside domain")
			}
			mask |= 1 << exponent
		}
		u := bits.OnesCount(mask)
		if u < 2 || u > 3 {
			panic("unexpected number of oriented tables")
		}
		total += u
	}
	return total
}
