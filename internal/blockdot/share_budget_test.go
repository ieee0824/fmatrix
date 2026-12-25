//go:build chainbench

package blockdot

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func budgetCheck(t *testing.T, a []int8, k, cap, actual, traffic int) {
	t.Helper()
	m := len(a) / k
	p := TryBudgetShare4(a, m, k, cap, 8<<20)
	if actual < 0 {
		if p != nil {
			t.Fatal("impossible cap", cap)
		}
		return
	}
	if p == nil {
		t.Fatal("missing", m, k, cap)
	}
	if size, io := p.Bytes()+4*p.WorkLen4(), 2*regretCost(p)[1]; size != actual || io != traffic {
		t.Fatal("got", size, io, "expected", actual, traffic, "under", cap)
	}
	checkShareTerms(t, p, a, func(f, n int) bool { return f >= 2 && n >= 2 })
	b := make([]int8, k*4)
	for i := range b {
		b[i] = int8(i*41 - 128)
	}
	dst := make([]int32, m*4)
	if err := p.MulGo4(dst, b, make([]uint32, p.WorkLen4())); err != nil || !slices.Equal(dst, jointReference(a, b, m, k)) {
		t.Fatal("product")
	}
}

func TestShareBudgetMissedPoint(t *testing.T) {
	a := []int8{}
	for i := range 6 {
		v := int8(127)
		if i%2 == 1 {
			v = -128
		}
		if i < 2 {
			a = append(a, v, v, v, v, v, v)
		} else {
			a = append(a, v, v, v, 0, v, 0)
		}
	}
	for _, test := range [][3]int{{71, -1, 0}, {72, 72, 148}, {73, 72, 148}, {74, 74, 146}, {75, 74, 146}, {76, 76, 140}, {math.MaxInt, 76, 140}} {
		budgetCheck(t, a, 6, test[0], test[1], test[2])
	}
	const full = (6 + 2) * 3 * (bits.UintSize / 8)
	if TryBudgetShare4(a, 6, 6, 76, full-1) != nil || TryBudgetShare4(a, 6, 6, 76, full) == nil ||
		TryBudgetShare4(nil, 6, 6, 76, full) != nil || TryBudgetShare4(a, 6, 6, 76, -1) != nil {
		t.Fatal("budget table or input size")
	}
}

func TestShareBudgetWide(t *testing.T) {
	a := regretInstance(16, 6, 71, 3)
	for _, test := range [][3]int{{117299, -1, 0}, {117300, 117300, 364680},
		{120869, 120800, 233580}, {120870, 120870, 225570}, {120900, 120900, 215280}} {
		budgetCheck(t, a, 96, test[0], test[1], test[2])
	}
	b := regretInstance(5, 5, 41, 3)
	budgetCheck(t, b, 25, 15699, 15644, 34844)
	budgetCheck(t, b, 25, 15700, 15700, 31900)
}

func TestShareBudgetClassTypes(t *testing.T) {
	for f := 1; f <= 512; f++ {
		for n := 1; n <= 256; n++ {
			bc, ba := f*n, 3*f*n
			sc, sa := f+n+5, 5*f+3*n+5
			var p shareProfile
			p.change(f, n, 1)
			if p.capacity != min(bc, sc) || p.access != ba && p.access != sa {
				t.Fatal(f, n, p)
			}
			for d, x := range p.moves {
				p.capacity += x * (d + 1)
				p.access -= x * (3 - d)
			}
			if p.access != min(ba, sa) || p.capacity != bc && p.capacity != sc {
				t.Fatal(f, n, p)
			}
		}
	}
}

// Enumerate every cut at small width. Keep the least traffic at each
// exact cost while expanding every class in the current partition.
// Includes dominated and equal-price alternatives, unlike the code under test.
func bruteBudget(rows []uint16, k int) map[int]int {
	all := make(map[int]int)
	for mask := 0; mask < 1<<(k-1); mask++ {
		cur := map[int]int{0: 0}
		start := 0
		for end := 1; end <= k; end++ {
			if end != k && mask>>(end-1)&1 == 0 {
				continue
			}
			freq := map[uint16]int{}
			for _, x := range rows {
				y := x & uint16((1<<end)-(1<<start))
				if y != 0 {
					freq[y]++
				}
			}
			for x, f := range freq {
				n := bits.OnesCount16(x)
				next := make(map[int]int)
				for c, a := range cur {
					for _, v := range [][2]int{{f * n, 3 * f * n}, {n + 5 + f, 3*n + 5 + 5*f}} {
						cost, val := v[0]+c, v[1]+a
						if prev, ok := next[cost]; !ok || val < prev {
							next[cost] = val
						}
					}
				}
				cur = next
			}
			start = end
		}
		for c, a := range cur {
			if prev, ok := all[c]; !ok || a < prev {
				all[c] = a
			}
		}
	}
	return all
}

func TestShareBudgetExhaust(t *testing.T) {
	rng := rand.New(rand.NewPCG(5296, 235))
	var checked, changed int
	for it := range 360 {
		k := 1 + it%7
		rows := []uint16{}
		for i := 0; i < 1+it%4; i++ {
			pat := uint16(rng.IntN(1 << k))
			for repeat := rng.IntN(11) + 1; repeat > 0; repeat-- {
				rows = append(rows, pat)
			}
		}
		ptr, ids := shareTestColumns(rows, k)
		p := newBudgetPath(ptr, ids, len(rows))
		ref := bruteBudget(rows, k)
		cmin, amin, last := math.MaxInt, math.MaxInt, math.MaxInt
		for c, a := range ref {
			cmin = min(cmin, c)
			amin = min(amin, a)
		}
		for c, a := range ref {
			if a == amin {
				last = min(last, c)
			}
		}
		if p.cap[k] != cmin || p.maxExtra != last-cmin || !p.fill(math.MaxInt, 1<<20) {
			t.Fatal(rows, cmin, last)
		}
		for i, q := range p.row(k) {
			want := math.MaxInt
			for c, a := range ref {
				if c <= cmin+i {
					want = min(want, a)
				}
			}
			if q != want {
				t.Fatal(rows, i, q, want)
			}
			checked++
		}
		if last > cmin {
			changed++
		}
	}
	t.Log("cases with a trade-off", changed, "budgets", checked)
	if changed != 53 || checked != 465 {
		t.Fatal("different corpus")
	}
}

func TestShareBudgetSigned(t *testing.T) {
	shareCases(func(a, b []int8, m, k int, _ []ShareRule) {
		if k > 517 && m > 1 {
			return
		}
		p := TryShare4(a, m, k, ShareTraffic)
		expected := 2 * regretCost(p)[1]
		actual := TryBudgetShare4(a, m, k, math.MaxInt, 16<<20)
		if actual == nil || actual.Bytes()+4*actual.WorkLen4() > p.Bytes()+4*p.WorkLen4() || 2*regretCost(actual)[1] != expected {
			t.Fatal("access minimum", m, k)
		}
		checkShareTerms(t, actual, a, func(f, n int) bool { return f >= 2 && n >= 2 })
	})
}
