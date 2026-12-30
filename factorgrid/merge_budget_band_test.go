package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestMergeBandTransition(t *testing.T) {
	r := rand.New(rand.NewPCG(2419, 5139))
	for trial := 0; trial < 2000; trial++ {
		step := 1 + r.IntN(47)
		if trial%2 == 1 {
			step = -step
		}
		cap := uint64(1 + r.IntN(101))
		b := budgetBatch{step: step, count: 1 + r.IntN(60), price: r.Uint64N(cap + 1)}
		n := 1 + r.IntN(140)
		a, out := make([]uint32, n), make([]uint32, n)
		q, via := make([]int32, n), make([]int32, n)
		for i := range a {
			a[i] = uint32(r.Uint64N(cap + 6))
		}
		b.transition(a, out, via, q, cap)
		for j := 0; j < n; j++ {
			best, num := cap+1, 0
			for k := 0; k <= b.count; k++ {
				i := j - k*step
				if i < 0 || i >= n {
					break
				}
				if cost := uint64(a[i]) + uint64(k)*b.price; cost < best {
					best, num = cost, k
				}
			}
			if uint64(out[j]) != best || best <= cap && int(via[j]) != num {
				t.Fatalf("step=%d count=%d cost=%d j=%d in=%v got=%d,%d want=%d,%d", step, b.count, b.price, j, a, out[j], via[j], best, num)
			}
		}
	}
}

// Even without an earlier residue path or exact small-cap shortcut,
// expanding the bands solves all of these sampled frontiers.
func TestMergeBandFrontier(t *testing.T) {
	count := 0
	for w := 1; w <= 8; w++ {
		for _, b := range []int{3, 4, 5, 6, 8, 12, 20, 40} {
			cap := budgetSmallTestFrontier(w, b, 100)
			for e := 1; e < len(cap); e++ {
				l, r := max(b, cap[e-1]+1), cap[e]
				if l > r {
					continue
				}
				last := 0
				for _, d := range []int{l, (l + r) / 2, r} {
					if d == last {
						continue
					}
					last = d
					p := bracketBudget(w, d, b)
					base := uint64(d - 1)
					z := MergeSplitDesign{PriceLower: base + p.floor, Lower: base + p.floor}
					h := p.refine(&z, 1<<24)
					c, err := MergeHierarchyTransposeRatio(d, h)
					if !z.Balanced || z.BandChecks == 0 || z.BandChecks > 1<<24 ||
						err != nil || c > w || z.Lower != base+uint64(e) || budgetSmallTestSplits(h) != z.Lower {
						t.Fatalf("d=%d B=%d w=%d want=%d got=%d checks=%d balanced=%v err=%v", d, b, w, e, z.Lower, z.BandChecks, z.Balanced, err)
					}
					count++
				}
			}
		}
	}
	if count != 5733 {
		t.Fatal(count)
	}
}

func TestMergeBandRepairLimits(t *testing.T) {
	for _, test := range [][4]int{{174, 4, 6, 16}, {778, 4, 8, 30}, {573, 5, 7, 108}} {
		d, b, w, extra := test[0], test[1], test[2], test[3]
		for _, checks := range []uint64{1, 17, 49, 133, 600, 2000, 12000, 1 << 24} {
			z := budgetTestSplits(t, d, b, w, checks)
			want := uint64(d - 1 + extra)
			if z.Lower > want || want > z.Splits || z.BandChecks > checks ||
				checks == 1<<24 && (!z.Balanced || !z.Exact()) {
				t.Fatalf("d=%d checks=%d lower=%d want=%d splits=%d balanced=%v", d, checks, z.Lower, want, z.Splits, z.Balanced)
			}
		}
	}
}

func TestMergeBandMillion(t *testing.T) {
	if testing.Short() {
		t.Skip("one million leaves")
	}
	for _, r := range [][4]int{{1000000, 9, 3599944, 108}, {1012091, 10, 2396542, 82}} {
		d, w, want, peak := r[0], r[1], uint64(r[2]), r[3]
		z := budgetTestSplits(t, d, 16384, w, 0)
		if !z.Exact() || z.Splits != want || !z.Balanced || z.Degree != peak || z.BandChecks > 1<<24 {
			t.Fatalf("d=%d w=%d bounds=[%d,%d] degree=%d checks=%d balanced=%v", d, w, z.Lower, z.Splits, z.Degree, z.BandChecks, z.Balanced)
		}
	}
}
