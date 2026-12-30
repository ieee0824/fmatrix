package orbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Price directly from the up to four physical corners, independently
// of the streaming tallies, refit and final materialization.
func twinPathOracle(a []int64, m, n int, r, c twinShape) int {
	price := 0
	for _, axis := range []twinShape{r, c} {
		for _, parent := range axis.parent {
			if parent >= 0 {
				price++
			}
		}
	}
	for i := range m {
		for j := range n {
			u, v := r.parent[i], c.parent[j]
			s, t := uint64(1), uint64(1)
			if r.negative[i] {
				s = -s
			}
			if c.negative[j] {
				t = -t
			}
			x := uint64(a[i*n+j])
			if u >= 0 {
				x -= s * uint64(a[u*n+j])
			}
			if v >= 0 {
				x -= t * uint64(a[i*n+v])
			}
			if u >= 0 && v >= 0 {
				x += s * t * uint64(a[u*n+v])
			}
			if x != 0 {
				price += 2
			}
		}
	}
	return price
}

func twinPathAllChoices(order []int, price func(twinShape) int) int {
	q := twinStar(len(order))
	q.order = order
	best := int(^uint(0) >> 1)
	var enumerate func(int)
	enumerate = func(i int) {
		if i == len(order) {
			best = min(best, price(q))
			return
		}
		id := order[i]
		q.parent[id], q.negative[id] = -1, false
		enumerate(i + 1)
		q.parent[id] = order[i-1]
		enumerate(i + 1)
		q.negative[id] = true
		enumerate(i + 1)
	}
	enumerate(1)
	return best
}

func TestTwinPathIndependentCuts(t *testing.T) {
	rng := rand.New(rand.NewPCG(83, 909))
	values := []int64{0, 0, 1, -1, 3, -3, -1 << 63, 1<<63 - 1}
	for trial := range 64 {
		m, n := 1+rng.IntN(5), 1+rng.IntN(5)
		a := make([]int64, m*n)
		for i := range a {
			a[i] = values[rng.IntN(len(values))]
		}
		_, ra, ca := twinAxes(a, m, n)
		r, _ := twinPathOrder(ra, m)
		c, _ := twinPathOrder(ca, n)
		nz := twinPathCollect(a, n, &r, &c, nil)
		twinPathEvaluate(a, n, &r, &c)
		want := 2 * nz
		for mode := range twinPathChoices {
			rt, ct := r.fixedShape(mode), c.fixedShape(mode)
			givenR := twinPathAllChoices(c.order, func(x twinShape) int {
				return twinPathOracle(a, m, n, rt, x)
			})
			givenC := twinPathAllChoices(r.order, func(x twinShape) int {
				return twinPathOracle(a, m, n, x, ct)
			})
			if givenR != r.fixedPrice(mode)+c.bestPrice(mode) ||
				givenC != c.fixedPrice(mode)+r.bestPrice(mode) ||
				givenR != twinPathOracle(a, m, n, rt, c.bestShape(mode)) ||
				givenC != twinPathOracle(a, m, n, r.bestShape(mode), ct) {
				t.Fatalf("price trial=%d mode=%d A=%v", trial, mode, a)
			}
			want = min(want, givenR, givenC)
			// Refitting an axis with an already cut opposite axis
			// has the same optimum as enumerating every signed cut.
			rb, cb := r.bestShape(mode), c.bestShape(mode)
			bestR := twinPathAllChoices(r.order, func(x twinShape) int {
				return twinPathOracle(a, m, n, x, cb)
			})
			bestC := twinPathAllChoices(c.order, func(x twinShape) int {
				return twinPathOracle(a, m, n, rb, x)
			})
			if cost := twinPathRefit(a, n, 1, rt, cb) + cb.links(); cost != bestR || twinPathOracle(a, m, n, rt, cb) != bestR {
				t.Fatal("row refit", trial, mode, cost, bestR)
			}
			if cost := twinPathRefit(a, 1, n, ct, rb) + rb.links(); cost != bestC || twinPathOracle(a, m, n, rb, ct) != bestC {
				t.Fatal("column refit", trial, mode, cost, bestC)
			}
		}
		p, err := CompileTwinPath(a, m, n)
		if err != nil {
			t.Fatal(err)
		}
		mul, add := p.Operations()
		if mul+add > want {
			t.Fatal(trial, mul, add, want)
		}
		checkTwin(t, p, a, m, n, false)
	}
}

func TestTwinPathShapeAndFallback(t *testing.T) {
	for _, shape := range [][2]int{{0, 1}, {2, 0}, {-2, -3}, {maxElements, 2}, {2, 2}} {
		if p, err := CompileTwinPath(nil, shape[0], shape[1]); p != nil || err != ErrShape {
			t.Fatal(shape, p, err)
		}
	}
	for _, tc := range []struct {
		m, n int
		a    []int64
		star bool
	}{
		{3, 7, make([]int64, 21), true},
		{2, 3, []int64{1, 2, 4, 8, 16, 32}, true},
		{1, 7, []int64{3, -3, 0, -1 << 63, 1, 1, 4}, false},
		{7, 1, []int64{3, -3, 0, -1 << 63, 1, 1, 4}, false},
		{4, 3, []int64{0, 0, 0, -7, 8, 7, 7, -8, -7, 0, 0, 0}, false},
		{3, 2, []int64{9, 9, -9, -9, 0, 0}, false},
	} {
		x := slices.Clone(tc.a)
		p, err := CompileTwinPath(x, tc.m, tc.n)
		if err != nil || !slices.Equal(x, tc.a) {
			t.Fatal(tc, err)
		}
		clear(x)
		checkTwin(t, p, tc.a, tc.m, tc.n, false)
		if tc.star && (p.RowLinks() != 0 || p.ColLinks() != 0) {
			t.Fatal("star", tc)
		}
	}
}

// An arbitrary permutation of signed powers of 3 gives distinct
// nonzero absolute sums along every nested chain. We also include a
// self-negative matching coefficient in some cases.
func TestTwinPathUnknownMatching(t *testing.T) {
	rng := rand.New(rand.NewPCG(1927, 371))
	for n := 1; n <= 30; n++ {
		pi := rng.Perm(n)
		b := make([]int64, n*n)
		value := int64(1)
		for i, j := range pi {
			x := value
			if rng.IntN(2) == 0 {
				x = -x
			}
			if i == n-1 && n%2 == 1 {
				x = -1 << 63
			}
			b[i*n+j] = x
			value *= 3
		}
		for i := range n {
			for j := range n {
				if i > 0 {
					b[i*n+j] += b[(i-1)*n+j]
				}
				if j > 0 {
					b[i*n+j] += b[i*n+j-1]
				}
				if i > 0 && j > 0 {
					b[i*n+j] -= b[(i-1)*n+j-1]
				}
			}
		}
		a := twinPathShuffle(b, n, rng, true)
		p, err := CompileTwinPath(a, n, n)
		if err != nil {
			t.Fatal(err)
		}
		checkTwin(t, p, a, n, n, true)
		if p.Lower() != 4*n-2 {
			t.Fatal(n, p.Lower())
		}
		_, ra, ca := twinAxes(a, n, n)
		r, okR := twinPathOrder(ra, n)
		c, okC := twinPathOrder(ca, n)
		match := make([]int, n)
		twinPathCollect(a, n, &r, &c, match)
		var rt, ct twinShape
		if !okR || !okC || !twinPathClean(a, n, &r, &c, match, &rt, &ct) || twinPathOracle(a, n, n, rt, ct) != 4*n-2 {
			t.Fatal("unmatched", n, pi, match)
		}
	}
}

func twinPathShuffle(b []int64, n int, rng *rand.Rand, signs bool) []int64 {
	rows, cols := rng.Perm(n), rng.Perm(n)
	rneg, cneg := make([]bool, n), make([]bool, n)
	for i := range n {
		rneg[i] = signs && rng.IntN(2) != 0
		cneg[i] = signs && rng.IntN(2) != 0
	}
	a := make([]int64, n*n)
	for i, r := range rows {
		for j, c := range cols {
			x := b[r*n+c]
			if rneg[i] != cneg[j] {
				x = -x
			}
			a[i*n+j] = x
		}
	}
	return a
}
