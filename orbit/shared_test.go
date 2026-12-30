package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Count actual output updates and distinct signed-magnitude products.
// Compute the offset term separately, without a virtual sample.
func sharedTestCost(raw []uint64, c uint64) int {
	products := make(map[uint64]bool)
	adds := 0
	use := func(z uint64) {
		if z != 0 {
			adds++
			if z != 1 && z != ^uint64(0) {
				if int64(z) < 0 {
					z = -z
				}
				products[z] = true
			}
		}
	}
	use(c)
	for _, x := range raw {
		use(x - c)
	}
	return adds + len(products)
}

// Brute force actual products at each observation and every midpoint.
// Use modular differences to obtain the two roots of 2c = x+y.
// This does not use the production score or the ordered sum streams.
func sharedTestGroup(raw []uint64, shifts bool) int {
	best := sharedTestCost(raw, 0)
	if !shifts {
		return best
	}
	for i, x := range raw {
		best = min(best, sharedTestCost(raw, x))
		for j := -1; j < i; j++ {
			var y uint64
			if j >= 0 {
				y = raw[j]
			}
			if (y-x)&1 != 0 {
				continue
			}
			z := x + ((y - x) >> 1)
			best = min(best, sharedTestCost(raw, z), sharedTestCost(raw, z^(1<<63)))
		}
	}
	return best
}

// Independent spanning tree oracle via the component counts above
// each integer threshold. Use one sign for all row groups.
func sharedTestOpt(a []int64, m, n int, labels []int, g int, noSigns bool) int {
	weights := make([][]int, n+1)
	for v := range weights {
		weights[v] = make([]int, n+1)
		for u := 0; u < v; u++ {
			best := 4*m + 1
			for _, sign := range []uint64{1, ^uint64(0)} {
				if sign != 1 && noSigns {
					continue
				}
				total := 0
				for id := range max(1, g) {
					var raw []uint64
					for i := range m {
						if g > 1 && labels[i] != id {
							continue
						}
						v0 := uint64(a[i*n+v-1])
						if u != 0 {
							v0 -= sign * uint64(a[i*n+u-1])
						}
						raw = append(raw, v0)
					}
					total += sharedTestGroup(raw, g > 0)
				}
				best = min(best, total)
			}
			if u != 0 {
				best++
			}
			weights[u][v], weights[v][u] = best, best
		}
	}
	total := 0
	for threshold := 0; threshold <= 4*m; threshold++ {
		seen := make([]bool, n+1)
		var visit func(int)
		visit = func(u int) {
			seen[u] = true
			for v, c := range weights[u] {
				if !seen[v] && c <= threshold {
					visit(v)
				}
			}
		}
		for i := range seen {
			if !seen[i] {
				visit(i)
				if i > 0 {
					total++
				}
			}
		}
	}
	return total
}

func sharedTestProduct(t *testing.T, p *SharedPlan, a []int64, width int, r *rand.Rand) {
	t.Helper()
	m, n := p.Rows(), p.Cols()
	buf := make([]int64, max(m, n)*width)
	for i := range buf {
		buf[i] = int64(r.Uint64())
	}
	want := make([]int64, m*width)
	for i := range m {
		for j := range n {
			for k := range width {
				want[i*width+k] += int64(uint64(a[i*n+j]) * uint64(buf[j*width+k]))
			}
		}
	}
	work := make([]int64, p.WorkLen(width))
	for i := range work {
		work[i] = int64(r.Uint64())
	}
	if err := p.Mul(buf[:m*width], buf[:n*width], width, work); err != nil || !slices.Equal(buf[:m*width], want) {
		t.Fatalf("m=%d n=%d width=%d error=%v A=%v got=%v want=%v", m, n, width, err, a, buf[:m*width], want)
	}
}

func TestSharedCostAndReuse(t *testing.T) {
	const low = -1 << 63
	tests := []struct {
		name                  string
		a                     []int64
		n, g                  int
		labels                []int
		limit, mul, add, keep int
	}{
		{"zeros", []int64{0, 0, 0, 0}, 2, 1, nil, 0, 0, 0, 0},
		{"offsetOnly", []int64{-9, -9, -9}, 1, 1, nil, 0, 1, 1, 0},
		{"unitOffsetAndResidual", []int64{-2, -1}, 1, 1, nil, 3, 0, 2, 0},
		{"offSupport", []int64{3, 5, 8}, 1, 1, nil, 4, 1, 4, 1},
		{"secondMidpoint", []int64{-3, -5, -8}, 1, 1, nil, 4, 1, 4, 1},
		{"thresholdCountsZero", []int64{4, 2}, 1, 1, nil, 2, 2, 2, 0},
		{"exactThirdKey", []int64{4, 2}, 1, 1, nil, 3, 1, 2, 1},
		{"approxTight", []int64{4, 2}, 1, 1, nil, 0, 2, 2, 0},
		{"modeUnitTie", []int64{6, 2, 3, 4}, 1, 1, nil, 0, 1, 4, 1},
		{"twoProductsKept", []int64{2, 4, 4, 8}, 2, 1, nil, 3, 2, 4, 2},
		{"slotsReused", []int64{-2, 2, -4, 4}, 1, 2, []int{1, 0, 1, 0}, 3, 2, 4, 1},
		{"noShift", []int64{2, 2, -2, -2, 1, -1, 0, low, low}, 1, 0, nil, 0, 2, 8, 0},
		{"fixedPoint", []int64{low, low, 0}, 1, 1, nil, 2, 1, 2, 1},
	}
	r := rand.New(rand.NewPCG(991, 47))
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := slices.Clone(tc.a)
			labels := slices.Clone(tc.labels)
			p, err := CompileShared(a, len(a)/tc.n, tc.n, labels, tc.g, tc.limit, false)
			if err != nil {
				t.Fatal(err)
			}
			clear(a)
			clear(labels)
			mul, add := p.Operations()
			if mul != tc.mul || add != tc.add || p.WorkLen(4) != 4*tc.n+tc.keep || p.RetainedBytes() == 0 || p.Groups() != tc.g {
				t.Fatalf("mul=%d add=%d keep=%d", mul, add, p.keep)
			}
			for _, width := range []int{1, 4} {
				sharedTestProduct(t, p, tc.a, width, r)
			}
		})
	}
}

func TestSharedAgainstSmallCompleteGraph(t *testing.T) {
	r := rand.New(rand.NewPCG(2013, 375))
	special := []int64{0, 0, 1, -1, 2, -2, 3, 7, 8, -1 << 63, 1<<63 - 1, 1 << 62, -1 << 62}
	for trial := 0; trial < 120; trial++ {
		m, n := 1+r.IntN(7), 1+r.IntN(5)
		g := r.IntN(m + 1)
		noSigns := trial%2 == 0
		var labels []int
		if g > 1 {
			labels = make([]int, m)
			for i := range m {
				labels[i] = i % g
			}
			r.Shuffle(m, func(i, j int) { labels[i], labels[j] = labels[j], labels[i] })
		}
		a := make([]int64, m*n)
		for i := range a {
			if trial%3 == 0 {
				a[i] = int64(r.IntN(5) - 2)
			} else if r.IntN(4) == 0 {
				a[i] = int64(r.Uint64())
			} else {
				a[i] = special[r.IntN(len(special))]
			}
		}
		opt := sharedTestOpt(a, m, n, labels, g, noSigns)
		for _, limit := range []int{0, 3, m + 1} {
			p, err := CompileShared(a, m, n, labels, g, limit, noSigns)
			if err != nil {
				t.Fatal(err)
			}
			mul, add := p.Operations()
			price := mul + add
			if price < opt || 3*price > 4*opt || (limit >= m+1 || g == 0) && price != opt {
				t.Fatalf("trial=%d A=%v groups=%v g=%d limit=%d got=%d opt=%d", trial, a, labels, g, limit, price, opt)
			}
			for _, width := range []int{1, 4} {
				sharedTestProduct(t, p, a, width, r)
			}
		}
	}
}

func TestSharedSignsAndGroups(t *testing.T) {
	a := []int64{2, -2, 3, -3}
	for _, noSigns := range []bool{true, false} {
		p, err := CompileShared(a, 2, 2, nil, 0, 0, noSigns)
		if err != nil {
			t.Fatal(err)
		}
		mul, add := p.Operations()
		want := 5
		if noSigns {
			want = 8
		}
		if mul+add != want {
			t.Fatalf("noSigns=%v got %d want %d", noSigns, mul+add, want)
		}
		sharedTestProduct(t, p, a, 4, rand.New(rand.NewPCG(18, 809)))
	}
	// A common edge sign must serve both groups. Opposite signs would
	// make both groups exact for this edge, which is not allowed.
	a = []int64{2, 2, 4, -4, 9, 9, 15, -15}
	labels := []int{0, 1, 0, 1}
	opt := sharedTestOpt(a, 4, 2, labels, 2, false)
	p, err := CompileShared(a, 4, 2, labels, 2, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	mul, add := p.Operations()
	if mul+add != opt {
		t.Fatalf("got %d want %d", mul+add, opt)
	}
	sharedTestProduct(t, p, a, 4, rand.New(rand.NewPCG(17, 392)))
}

func TestSharedBadInputs(t *testing.T) {
	a := []int64{2, 4}
	for _, tc := range []struct {
		m, n, g, limit int
		labels         []int
	}{
		{0, 1, 0, 0, nil}, {2, 2, 1, 0, nil}, {2, 1, -1, 0, nil},
		{2, 1, 1, -1, nil}, {2, 1, 0, 0, []int{0, 0}}, {2, 1, 1, 0, []int{0, 0}},
		{2, 1, 2, 0, nil}, {2, 1, 2, 0, []int{0, 0}}, {2, 1, 2, 0, []int{-1, 1}},
		{2, 1, 2, 0, []int{0, 2}}, {2, 1, 3, 0, []int{0, 1}},
	} {
		if p, err := CompileShared(a, tc.m, tc.n, tc.labels, tc.g, tc.limit, false); err != ErrShape || p != nil {
			t.Fatalf("tc=%+v err=%v", tc, err)
		}
	}
	p, err := CompileShared(a, 2, 1, nil, 1, 3, false)
	if err != nil {
		t.Fatal(err)
	}
	var none *SharedPlan
	if none.WorkLen(1) != 0 || none.Mul(nil, nil, 1, nil) != ErrShape || p.WorkLen(0) != 0 || p.WorkLen(maxElements+1) != 0 {
		t.Fatal("invalid width or nil receiver")
	}
	y := []int64{33, 44}
	x := []int64{9}
	w := []int64{55, 66}
	if p.Mul(y, x, 1, w[:1]) != ErrWork || p.Mul(y, nil, 1, w) != ErrShape ||
		p.Mul(y[:1], x, 1, w) != ErrShape || p.Mul(y, x, 0, w) != ErrShape ||
		!slices.Equal(y, []int64{33, 44}) || !slices.Equal(w, []int64{55, 66}) {
		t.Fatal("shape/work failure mutated buffers or returned wrong error")
	}
}
