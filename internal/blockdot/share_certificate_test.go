//go:build chainbench

package blockdot

import (
	"math"
	"math/bits"
	"reflect"
	"slices"
	"testing"
)

// Exact for this test: at most four distinct rows, each repeated c
// times. Enumerate every partition and every legal support choice.
type fourWaySupport struct {
	rows uint8
	n    int
}

type smallDeal struct {
	base, raw, steps, cuts int
	direct                 [4]int
}

func smallSchedules(rows [4]uint8, c, width int) ([]int8, []smallDeal, [4]int, [4]uint8, int, int) {
	var legal [4]uint8
	plans := make([]smallDeal, 0, 24)
	best, full := math.MaxInt, math.MaxInt
	sizes := [4]int{}
	a := make([]int8, width*4*c)
	for i, row := range rows {
		sizes[i] = bits.OnesCount8(row)
		for j := range c {
			for x := range width {
				a[width*(i*c+j)+x] = int8((row >> x) & 1)
			}
		}
	}
	for cuts := range 1 << (width - 1) {
		var class [12]fourWaySupport
		d := 0
		start := 0
		for end := 1; end <= width; end++ {
			if end < width && cuts>>(end-1)&1 == 0 {
				continue
			}
			mask := uint8(1<<end-1) ^ uint8(1<<start-1)
			var sets [64]uint8
			for g, x := range rows {
				sets[x&mask] |= 1 << g
			}
			for pattern, users := range sets {
				count := bits.OnesCount(uint(pattern))
				if count < 2 || c*bits.OnesCount8(users) < 2 {
					continue
				}
				for i := range 4 {
					if users>>i&1 != 0 {
						legal[i] |= uint8(pattern)
					}
				}
				class[d] = fourWaySupport{users, count}
				d++
			}
			start = end
		}
		for use := 0; use < 1<<d; use++ {
			direct, refs := sizes, [4]int{}
			steps := 16 * 4 * c
			base, raw := 0, 0
			if use != 0 {
				steps += 4
			}
			for i, x := range class[:d] {
				if use>>i&1 == 0 {
					continue
				}
				build := [7]int{0, 0, 14, 20, 28, 32, 38}[x.n]
				steps += build
				base += 16 * build
				for j := range 4 {
					if x.rows>>j&1 != 0 {
						refs[j]++
						direct[j] -= x.n
					}
				}
			}
			for i, u := range direct {
				base += c * (73*u + 144*refs[i])
				raw += c * u
				if refs[i] > 0 {
					steps += c * (4 + 9*refs[i])
				}
				if u > 0 {
					steps += c * (17 + 18*(u/4) + 6*(u%4))
				}
			}
			best = min(best, steps)
			if use == 0 {
				full = min(full, steps)
			}
			plans = append(plans, smallDeal{base, raw, steps, cuts, direct})
		}
	}
	return a, plans, sizes, legal, best, full
}

func checkFourPrices(t *testing.T, rows [4]uint8, c int) (int, int, int) {
	a, plans, sizes, legal, best, full := smallSchedules(rows, c, 4)
	lower := 0
	for extra := 0; extra <= 128; extra++ {
		line := math.MaxInt
		for _, p := range plans {
			line = min(line, p.base+extra*p.raw)
		}
		// Explicit enumeration of the tiny row relaxation.
		correction := [5]int{0, 295, 318, 341, 268}
		for j, n := range sizes {
			lo := correction[n] - extra*n
			for u := n - bits.OnesCount8(legal[j]); u <= n-2; u++ {
				lo = min(lo, 64+correction[u]-extra*u)
			}
			line += c * lo
		}
		lower = max(lower, min(full, 16*4*c+((line+64+15)>>4)))
	}
	x := CertifyShare4(a, 4*c, 4)
	if !x.Complete || x.Queries > 9 || int(x.Lower) != lower || int(x.Steps) < best ||
		x.Steps > x.BaseSteps || lower > best || x.BaseLower > x.Lower ||
		x.Plan.StepsA32() != x.Steps {
		t.Fatal(rows, c, x, lower, best)
	}
	return len(plans), int(x.Steps) - best, int(x.Steps) - lower
}

func TestDualFour(t *testing.T) {
	var rows [4]uint8
	for _, c := range []int{1, 3, 10} {
		count, plans, loss, gap, cert := 0, 0, 0, 0, 0
		exact, worst := 0, 0
		var trial func(int, uint8)
		trial = func(i int, start uint8) {
			if i == 4 {
				p, l, g := checkFourPrices(t, rows, c)
				count++
				plans += p
				loss += l
				if l == 0 {
					exact++
				}
				worst = max(worst, l)
				gap += g
				if g == 0 {
					cert++
				}
				return
			}
			for v := start; v <= 15; v++ {
				rows[i] = v
				trial(i+1, v)
			}
		}
		trial(0, 1)
		t.Log("copies", c, "cases", count, "plans", plans, "loss", loss, "gap", gap, "certified", cert, "exact", exact, "worst", worst)
		want := map[int][6]int{
			1:  {33442, 1042, 10633, 1868, 2845, 21},
			3:  {68916, 2952, 3245, 2983, 2988, 41},
			10: {68916, 0, 0, 3060, 3060, 0},
		}
		if count != 3060 || [6]int{plans, loss, gap, cert, exact, worst} != want[c] {
			t.Fatal("changed enumeration or candidate policy")
		}
	}
}

// Sharing positions 0,1 in just rows two and three wins by a single
// instruction. For every nonnegative price that plan loses in the
// proxy to cutting after column two and sharing across all three rows.
func TestDualMiss(t *testing.T) {
	_, loss, gap := checkFourPrices(t, [4]uint8{1, 3, 3, 7}, 1)
	if loss != 1 || gap < loss {
		t.Fatal(loss, gap)
	}
}

func TestDualCoverage(t *testing.T) {
	// Same endpoints with an extra middle position are not an equal pair.
	a := []int8{
		1, 0, 0, 1, 0, 1,
		1, 0, 2, 1, 0, 1,
		2, 1, 0, 2, 1, 2,
		1, 0, 1, 1, 0, 1,
	}
	p := newPricedColumns(a, 4, 6)
	// In the second row the middle coefficient is in its own group.
	for i, c := range []int{3, 3, 0, 3, 0, 2} {
		if p.sizes[i].covered != c {
			t.Fatal(i, p.sizes)
		}
	}
	data := make([]int8, 257*2)
	for _, width := range []int{257, 256} {
		clear(data)
		for g := range 2 {
			data[g*257] = 1
			data[g*257+width-1] = -1
		}
		if q := newPricedColumns(data, 2, 257); q.sizes[0].covered != 0 {
			t.Fatal("crossed coefficients")
		}
		for g := range 2 {
			data[g*257+width-1] = 1
		}
		want := 0
		if width == 256 {
			want = 2
		}
		if q := newPricedColumns(data, 2, 257); q.sizes[0].covered != want {
			t.Fatal(width)
		}
	}
	// A matching prefix and suffix can cover the middle position twice.
	cols := [][]int{{1, 0}, {0, 1}, {1, 0}}
	ptr, ids := []int{0}, []int{}
	for _, xs := range cols {
		ids = append(ids, xs...)
		ptr = append(ptr, len(ids))
	}
	for _, r := range shareCoverage(ptr, ids, 2, 2) {
		if r.covered != 3 {
			t.Fatal("counted twice")
		}
	}
}

func TestDualProducts(t *testing.T) {
	if CertifyShare4(nil, 1, 1) != nil {
		t.Fatal("empty source")
	}
	shareCases(func(a, b []int8, m, k int, rules []ShareRule) {
		if k > 517 {
			return
		}
		d := CertifyShare4(a, m, k)
		p, _ := PickShare4(a, m, k)
		if d == nil || d.BaseSteps != p.StepsA32() || d.BaseLower > d.Lower || d.Lower > d.Steps || d.Steps > d.BaseSteps ||
			d.Queries > 9 || !d.Complete {
			t.Fatal(m, k, d)
		}
		y := make([]int32, 4*m)
		if d.Plan.MulGo4(y, b, make([]uint32, d.Plan.WorkLen4())) != nil || !slices.Equal(y, jointReference(a, b, m, k)) {
			t.Fatal("product")
		}
		if d.Adjustment == 0 && !reflect.DeepEqual(d.Plan, p) {
			t.Fatal("tie order")
		}
	})
	for n := range 65537 {
		if groupResidue(n) != directRemainder(n) {
			t.Fatal("residual", n)
		}
	}
}
