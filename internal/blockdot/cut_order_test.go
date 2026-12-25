//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCutOrdering(t *testing.T) {
	rng := rand.New(rand.NewPCG(48277, 37))
	for i := range 112 {
		m, k := 1+rng.IntN(20), 1+rng.IntN(330)
		if i == 0 {
			m, k = 3, 1028
		}
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for j := range b {
			b[j] = int8(rng.Uint32())
		}
		active := 0
		for j := range k {
			used := false
			for t := range m {
				if i == 0 {
					a[t*k+j] = int8(t - 1)
				} else if i != 1 && rng.IntN(4) == 0 {
					a[t*k+j] = int8(rng.IntN(7) - 3)
				}
				used = used || a[t*k+j] != 0
			}
			if used {
				active++
			}
		}
		best := int(^uint(0) >> 1)
		want := jointReference(a, b, m, k)
		for _, opt := range []bool{false, true} {
			p := TryOrderedCut4(a, m, k, opt)
			if p == nil || !opt && len(p.positions) != active {
				t.Fatal("ordered incidence", m, k, opt)
			}
			cost := p.Bytes() + 4*p.WorkLen4()
			if cost > best {
				t.Fatal("lost incidence solution", m, k, opt)
			}
			best = cost
			dst := make([]int32, 4*m)
			if p.MulGo4(dst, b, make([]uint32, p.WorkLen4())) != nil || !slices.Equal(dst, want) {
				t.Fatal("positions must address original operand", m, k, opt)
			}
			if i == 0 && len(p.size) != 5 {
				t.Fatal("split 1028 identical columns")
			}
		}
	}
	if TryOrderedCut4(nil, 3, 0, false) != nil {
		t.Fatal("invalid inner width")
	}
}
