package main

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/orbit"
)

// For an interval of width <= 8, direct evaluation at each integer
// in it also finds the modular minimum. The antipodal midpoint cannot
// gain a zero or unit match, and has the same number of reflected pairs.
func sharedSmallCost(a []int64, c int64) int {
	n := 0
	seen := [9]bool{}
	use := func(x int64) {
		if x < 0 {
			x = -x
		}
		if x != 0 {
			n++
		}
		if x > 1 && !seen[x] {
			n++
			seen[x] = true
		}
	}
	use(c)
	for _, x := range a {
		use(x - c)
	}
	return n
}

func TestSharedAllShortIntervals(t *testing.T) {
	tables, outside, sharp := 0, 0, 0
	for width := 1; width <= 8; width++ {
		for mask := 0; mask < 1<<(width-1); mask++ {
			a := []int64{int64(width)}
			for i := 1; i < width; i++ {
				if mask&(1<<(i-1)) != 0 {
					a = append(a, int64(i))
				}
			}
			restricted := sharedSmallCost(a, 0)
			for _, x := range a {
				restricted = min(restricted, sharedSmallCost(a, x))
			}
			opt := restricted
			for c := 1; c < width; c++ {
				opt = min(opt, sharedSmallCost(a, int64(c)))
			}
			if opt < restricted {
				if width < 8 {
					t.Fatalf("unexpected off-support optimum %v", a)
				}
				outside++
			}
			for _, limit := range []int{0, len(a) + 1} {
				p, err := orbit.CompileShared(a, len(a), 1, nil, 1, limit, false)
				if err != nil {
					t.Fatal(err)
				}
				mul, add := p.Operations()
				cost := mul + add
				if cost < opt || limit == 0 && (cost < restricted || 3*cost > 4*opt) || limit > 0 && cost != opt {
					t.Fatalf("a=%v limit=%d got=%d want=%d", a, limit, cost, opt)
				}
				if limit == 0 && 3*cost == 4*opt {
					sharp++
				}
			}
			tables++
		}
	}
	if tables != 255 || outside != 2 || sharp == 0 {
		t.Fatal(tables, outside, sharp)
	}
	t.Logf("supports=%d strictly outside=%d tight 4/3=%d", tables, outside, sharp)
}

func TestSharedUnitPriceGap(t *testing.T) {
	// Frequencies including the extra zero are (q,1,q).
	// Individual nonunit multiplications favor center 1 uniquely.
	// Count shared products for that same fixed center separately.
	for _, q := range []int{3, 4, 8, 16, 32, 64} {
		a := make([]int64, 2*q)
		a[q-1] = 1
		for j := q; j < len(a); j++ {
			a[j] = 2
		}
		if sharedSmallCost(a, 1) != 2*q {
			t.Fatal(q)
		}
		for _, limit := range []int{0, 3} {
			p, e := orbit.CompileShared(a, len(a), 1, nil, 1, limit, false)
			if e != nil {
				t.Fatal(e)
			}
			mul, add := p.Operations()
			if mul != 1 || add != q+1 {
				t.Fatalf("q=%d limit=%d products=%d adds=%d", q, limit, mul, add)
			}
		}
		t.Logf("q=%d shared=%d same center as per-occurrence pricing=%d", q, q+2, 2*q)
	}
}

// A larger direct product also exercises the radix path, separately
// fitted shifts, and a mixture of narrow and wide supports. This is
// a deterministic verification case, not a performance measurement.
func TestSharedManyColumns(t *testing.T) {
	m, n := 64, 32
	if !testing.Short() {
		m, n = 128, 64
	}
	r := rand.New(rand.NewPCG(741, 865))
	labels := make([]int, m)
	a := make([]int64, m*n)
	for i := range m {
		labels[i] = i % 3
		for j := range n {
			v := int64(r.IntN(3) - 1)
			if labels[i] == 1 {
				v = int64(r.Uint64())
			} else if labels[i] == 2 {
				v = (int64(j%7) - 3) * int64(i%5+1)
			}
			a[i*n+j] = v
		}
	}
	const width = 4
	x := make([]int64, n*width)
	for i := range x {
		x[i] = int64(r.Uint64())
	}
	want := make([]int64, m*width)
	for i := range m {
		for j := range n {
			for k := range width {
				want[i*width+k] += a[i*n+j] * x[j*width+k]
			}
		}
	}
	var costs []int
	for _, limit := range []int{0, 5, m + 1} {
		p, e := orbit.CompileShared(a, m, n, labels, 3, limit, false)
		if e != nil {
			t.Fatal(e)
		}
		y := make([]int64, len(want))
		if e := p.Mul(y, x, width, make([]int64, p.WorkLen(width))); e != nil || !slices.Equal(y, want) {
			t.Fatalf("limit=%d error=%v", limit, e)
		}
		mul, add := p.Operations()
		costs = append(costs, mul+add)
		t.Logf("m=%d n=%d limit=%d products=%d adds=%d retained=%d scratch=%d", m, n, limit, mul, add, p.RetainedBytes(), p.WorkLen(width))
	}
	if costs[0] < costs[1] || costs[1] < costs[2] || 3*costs[0] > 4*costs[2] {
		t.Fatal(costs)
	}
}
