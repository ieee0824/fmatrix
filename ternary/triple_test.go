package ternary

import "testing"

func TestTripleTailStagesOnlyWhenRequired(t *testing.T) {
	const m = 35
	for _, strategy := range []Strategy{Auto, Vector, Fixed, Pooled} {
		for k := 1; k < 128; k++ {
			a := values(m*k, true, uint64(193+k))
			a[0] = 1
			p, err := Pack(a, m, k, Options{Strategy: strategy, Rows: 16})
			if err != nil {
				t.Fatal(err)
			}
			s, err := p.Sizes(3)
			if err != nil {
				t.Fatal(err)
			}
			if strategy == Pooled && k <= 3 {
				if s.Right != 4*k || s.Output != 64 {
					t.Fatal(strategy, k, s)
				}
			} else if s.Right != 0 || s.Output != 0 {
				t.Fatal(strategy, k, s)
			}
			for _, n := range []int{3, 7, 11} {
				product(t, p, a, n)
			}
		}
	}
}
