package digitwork

import (
	"math"
	"testing"
)

// A pair of adjacent digits may straddle a borrow. Exercise both the
// low pair and the high pair, including a highest bit at position 63.
func TestSparseGuardPairs(t *testing.T) {
	for _, d := range []int{3, 4, 7, 8, 9} {
		b, lanes := 1<<d, 64/d
		var unit uint64
		for j := 0; j < lanes; j++ {
			unit |= uint64(1) << (d * j)
		}
		for _, q := range []int{b / 4, 3 * b / 8} {
			for _, first := range []int{0, lanes - 2} {
				for lo := q - b; lo < b-q; lo++ {
					for hi := q - b; hi < b-q; hi++ {
						z := uint64(lo)<<(first*d) + uint64(hi)<<((first+1)*d)
						y := z + uint64(q)*unit
						flags := y & (uint64(b/2) * unit)
						if q == 3*b/8 {
							flags &= y << 1
						}
						ok := lo >= -q && lo < q && hi >= -q && hi < q
						if (flags == 0) != ok {
							t.Fatalf("d=%d q=%d first=%d pair=%d,%d flags=%x", d, q, first, lo, hi, flags)
						}
						if ok {
							r := y >> (first * d)
							if int(r&uint64(b-1))-q != lo || int((r>>d)&uint64(b-1))-q != hi {
								t.Fatalf("failed recovery of %d,%d", lo, hi)
							}
						}
					}
				}
			}
			// The initial upper bound b-q-1 is attained. One extra
			// positive term can wrap the top digit and appear valid.
			z := uint64(b-q) << ((lanes - 1) * d)
			if (z+uint64(q)*unit)&(uint64(b/2)*unit) != 0 {
				t.Fatal("expected a false pass beyond the bound")
			}
		}
	}
}

// One output digit. Collect escaped probability, avoiding 1 - success.
func sparseGuardFailure(ends, radii []int) float64 {
	k := ends[len(ends)-1]
	a, b := make([]float64, 2*k+3), make([]float64, 2*k+3)
	a[k+1] = 1
	escaped := 0.0
	for step, checkpoint := 1, 0; step <= k; step++ {
		for i := k + 1 - step; i <= k+1+step; i++ {
			b[i] = (2*a[i-1] + 5*a[i] + 2*a[i+1]) / 9
		}
		a, b = b, a
		if step == ends[checkpoint] {
			q := radii[checkpoint]
			for s := -step; s <= step; s++ {
				if s < -q || s >= q {
					escaped += a[k+1+s]
					a[k+1+s] = 0
				}
			}
			checkpoint++
		}
	}
	return escaped
}

func TestSparseGuardExpectations(t *testing.T) {
	for _, tc := range []struct {
		d           int
		ends, radii []int
		want        float64
	}{
		{8, []int{125, 224}, []int{64, 64}, 1.1633738021026065e-10},
		{9, []int{260, 515, 770, 1024}, []int{128, 128, 128, 128}, 1.915312942878037e-9},
		{7, []int{60, 105, 135, 165, 195, 224}, []int{32, 48, 48, 48, 48, 48}, 1.5159090997528772e-6},
		{8, []int{180, 305, 430, 525, 585, 645, 705, 765, 825, 885, 945, 1005, 1024},
			[]int{64, 64, 64, 96, 96, 96, 96, 96, 96, 96, 96, 96, 96}, 1.211279148359526e-5},
	} {
		for i, end := range tc.ends {
			from, p := 0, 1
			if i != 0 {
				from, p = tc.ends[i-1], tc.radii[i-1]
			}
			if end-from > (1<<tc.d)-p-tc.radii[i] {
				t.Fatalf("unsafe checkpoint at %d", end)
			}
		}
		got := sparseGuardFailure(tc.ends, tc.radii)
		if math.Abs(got-tc.want) > 1e-12*tc.want {
			t.Fatalf("d=%d got %.16g want %.16g", tc.d, got, tc.want)
		}
	}
}

// Exhaust all pairs of width-r ternary words, counting true requested
// nodes and their ancestors independently of the occupancy formula.
func TestSparseRequestedAncestors(t *testing.T) {
	for r, states := 1, 3; r <= 5; r, states = r+1, states*3 {
		h := (states - 1) / 2
		total := 0
		for a := -h; a <= h; a++ {
			for b := -h; b <= h; b++ {
				var seen [122]bool
				for _, x := range [2]int{a, b} {
					for x != 0 {
						if x < 0 {
							x = -x
						}
						if seen[x] {
							break
						}
						seen[x] = true
						p := 1
						for x > (3*p-1)/2 {
							p *= 3
						}
						x -= p
						if x != 0 {
							total++
						}
					}
				}
			}
		}
		// Each specific signed pair at height j occupies 2/3^j of
		// all possible words. Count the complement for both rows.
		want := 0
		for power := 3; power <= states; power *= 3 {
			miss := states - 2*(states/power)
			want += (power/3 - 1) * (states*states - miss*miss)
		}
		if total != want {
			t.Fatalf("r=%d got %d want %d", r, total, want)
		}
	}
}
