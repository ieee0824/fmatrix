package main

import "testing"

// One disjoint block of 128 nonzero terms per middle row realizes
// any prescribed graph of 128 -> -127 errors for b=255. Isolated
// columns and all unused rows have zero product.
func TestEnergyPeelingGraphs(t *testing.T) {
	for _, tc := range []struct {
		h, n                    int
		cycle                   bool
		missing, probes, rounds int
	}{
		{2, 2, true, 4, 0, 1}, // 1 XOR 2 = 3 is out of bounds.
		{3, 3, true, 4, 4, 1}, // The same collision now points to good cells.
		{7, 8, false, 0, -1, 4},
		{8, 9, false, 2, 47, 4}, // A 16-edge path needs one more row pass.
	} {
		h, n := tc.h, tc.n
		k := 128 * h
		p := &energyPlan{h: h, k: k, n: n, base: make([]int, h), rowLabels: make([]uint32, 2*k)}
		p.colLabels[0] = make([]uint32, k)
		r := &rowData{m: 3 * h, k: k, n: n, a: make([]int8, 3*h*k)}
		r.b[0] = make([]int8, k*n)
		dst := make([]float32, 3*h*n)
		var st energyStats
		for i := range h {
			p.base[i] = 255
			if tc.cycle && i >= 2 {
				continue
			}
			for u := 128 * i; u < 128*(i+1); u++ {
				r.a[(i+h)*k+u] = 1
				p.rowLabels[k+u] = uint32(i + 1)
				for _, c := range []int{i, i + 1} {
					if tc.cycle {
						c -= i
					}
					r.b[0][u*n+c] = 1
					if u == 128*i {
						dst[(i+h)*n+c] = -127
						dst[(i+2*h)*n+c] = 1
						st.missing += 255
					}
				}
			}
		}
		p.labels(r.b[0], 0)
		s := p.scratchRepair()
		s.repair(p, r, 0, dst, &st)
		if st.missing != int64(255*tc.missing) || tc.probes >= 0 && st.probes != tc.probes || st.rounds != tc.rounds {
			t.Fatal(tc, st)
		}
		if !tc.cycle && st.missing != 0 {
			s.repair(p, r, 0, dst, &st)
			if st.missing != 0 || st.rounds != 5 {
				t.Fatal(tc, st)
			}
		}
		if st.missing == 0 {
			for i := range h {
				for j := range n {
					want := float32(0)
					if j == i || j == i+1 {
						want = 128
					}
					if dst[(i+h)*n+j] != want || dst[(i+2*h)*n+j] != 0 {
						t.Fatal(tc, i, j)
					}
				}
			}
		}
	}
}
