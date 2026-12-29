package main

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
)

// base=0 and -1 denote distinct, nonmonotone profiles with or
// without a parity mismatch at the endpoints. No matrix labels are
// passed to the recognition methods.
type layerSpec struct{ k, r, base, extra int }

func layerCases() []layerSpec {
	var out []layerSpec
	for _, k := range []int{5, 8, 16, 32, 65} {
		out = append(out, layerSpec{k, 2, 2, 0})
	}
	out = append(out, layerSpec{16, 2, 2, 840})
	for r := 3; r <= 7; r++ {
		out = append(out, layerSpec{2 * r, r, 2, 0})
	}
	out = append(out, layerSpec{8, 4, 2, 490}, layerSpec{12, 6, 2, 924})
	for _, q := range []int{3, 4, 0, -1} {
		for r := 4; r <= 6; r++ {
			out = append(out, layerSpec{2 * r, r, q, 0})
		}
	}
	return out
}

func (s layerSpec) group() string {
	switch {
	case s.r == 2:
		return "edges"
	case s.base > 0:
		return fmt.Sprintf("center%d", s.base)
	case s.base == 0:
		return "odd"
	default:
		return "repair"
	}
}
func (s layerSpec) name() string { return fmt.Sprintf("%s-%02d-%04d", s.group(), s.k, s.extra) }
func (s layerSpec) size() int {
	n := 1
	for j := 1; j <= s.r; j++ {
		n = n * (s.k - j + 1) / j
	}
	return n + s.extra
}
func (s layerSpec) weights() []int64 {
	if s.base <= 0 {
		w := []int64{1, 9, 15, 3, 11, 5, 13, 7}[:s.r+1]
		if s.base < 0 {
			w[s.r] = 2
		}
		return w
	}
	w := make([]int64, s.r+1)
	w[0] = 1
	for i := 1; i <= s.r; i++ {
		w[i] = w[i-1] * int64(s.base)
	}
	return w
}

type layerBits [2]uint64

// Generate the subsets independently of the decoder. The 65-point
// case exercises labels that cannot fit into a single machine word.
func (s layerSpec) masks() []layerBits {
	set := make([]layerBits, 0, s.size()-s.extra)
	var visit func(layerBits, int, int)
	visit = func(u layerBits, k, r int) {
		if r == 0 {
			set = append(set, u)
			return
		}
		for i := r - 1; i < k; i++ {
			v := u
			v[i/64] |= 1 << (i % 64)
			visit(v, i, r-1)
		}
	}
	visit(layerBits{}, s.k, s.r)
	if len(set) != cap(set) {
		panic("layer order")
	}
	return set
}

type knownLayer struct{ rows, cols []labelScale }

func labelRank(i int) int {
	if i < 0 {
		return ^i
	}
	return i
}

func (s layerSpec) input() (hiddenInput, knownLayer) {
	m := s.size()
	n := m - s.extra
	rng := rand.New(rand.NewPCG(255, uint64(s.k*100000+s.r*10000+s.extra)))
	makeSide := func(input bool) []labelScale {
		order := rng.Perm(m)
		seen := make([]bool, n)
		side := make([]labelScale, m)
		for i := m - 1; i >= 0; i-- {
			id := order[i]
			if id >= n {
				id = rng.IntN(max(1, n/8))
			}
			w := rng.Int64N(7) + 1
			if rng.IntN(2) != 0 {
				w = -w
			}
			side[i] = labelScale{id, w}
			if seen[id] && input {
				side[i].row = ^id
			}
			seen[id] = true
		}
		return side
	}
	z := knownLayer{makeSide(false), makeSide(true)}
	masks, w := s.masks(), s.weights()
	a := make([]int64, m*m)
	var peak int64
	for i, u := range z.rows {
		var total int64
		x := masks[u.row]
		for j, v := range z.cols {
			y := masks[labelRank(v.row)]
			d := bits.OnesCount64(x[0]&^y[0]) + bits.OnesCount64(x[1]&^y[1])
			a[i*m+j] = w[d] * u.scale * v.scale
			total += max(a[i*m+j], -a[i*m+j])
		}
		peak = max(peak, total)
	}
	if peak > (1<<53)/127 {
		panic("layer precision")
	}
	return hiddenInput{fixture{spec{group: s.group()}, m, a, true}, peak, 127}, z
}
