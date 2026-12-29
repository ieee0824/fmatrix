package factorgrid

import (
	"math"
	"math/rand/v2"
	"testing"
)

func exhaustiveJoint(t *testing.T, l Layout, v view, cap int) ([2]price, int) {
	t.Helper()
	order := make([]int, len(l.Axes))
	for i := range order {
		order[i] = i
	}
	total := 0
	best := [2]price{{last: -1}, {last: -1}}
	var walk func(int, int)
	walk = func(pos, n int) {
		if pos < len(order) {
			for i := pos; i < len(order); i++ {
				g := l.Axes[order[i]]
				if n/g.Cols*g.Rows > cap {
					continue
				}
				order[pos], order[i] = order[i], order[pos]
				walk(pos+1, n/g.Cols*g.Rows)
				order[pos], order[i] = order[i], order[pos]
			}
			return
		}
		b := permute(l, order)
		_, d := strip(v, b)
		cost, ops := scanPrices(t, d, b)
		bytes, count := scanBits(cost)
		total += count
		p := price{ops, bytes, 0}
		for i := range best {
			if p.before(best[i], Objective(i)) {
				best[i] = p
			}
		}
	}
	walk(0, l.Width)
	return best, total
}

func checkJoint(t *testing.T, rng *rand.Rand, a []int64, m, n, extra int) (int, int) {
	t.Helper()
	l, err := Analyze(a, m, n)
	if err != nil {
		t.Fatal(err)
	}
	cap := max(l.Height, l.Width) + min(extra, m*n)
	v, _ := source(a, m, n)
	best, count := exhaustiveJoint(t, l, v, cap)
	improved := 0
	for _, goal := range []Objective{OperationsFirst, StorageFirst} {
		p, err := CompileJoint(a, m, n, goal, extra)
		if err != nil {
			t.Fatal(err)
		}
		checkApplication(t, a, m, n, rng, p)
		checkPaths(t, a, m, n, p)
		bill := func(x *Matrix) price {
			s := x.Stats()
			return price{s.Additions + s.Multiplies - m - n - (n - l.Width), uint64(s.Coefficients*8 + s.IndexBytes), 0}
		}
		if z := bill(p); z != best[goal] || p.live > cap {
			t.Fatal(l.Axes, goal, cap, z, best, p.Steps())
		}
		prev, err := CompileExtra(a, m, n, goal, extra)
		if err != nil {
			t.Fatal(err)
		}
		if best[goal].before(bill(prev), goal) {
			improved++
		}
	}
	return count, improved
}

func TestJointOrder(t *testing.T) {
	rng := rand.New(rand.NewPCG(223, 73))
	total, wins := 0, 0
	tests := 0
	run := func(a []int64, m, n, e int) {
		k, w := checkJoint(t, rng, a, m, n, e)
		total += k
		wins += w
		tests++
	}
	for _, axes := range [][]Axis{
		{{2, 4}, {2, 4}, {4, 2}, {4, 2}},
		{{3, 5}, {3, 3}, {4, 3}},
		{{2, 2}, {3, 2}, {2, 3}, {3, 3}},
		{{3, 3}, {3, 3}, {3, 3}},
		{{3, 2}, {2, 3}, {3, 2}, {2, 3}},
	} {
		for i := range 24 {
			a, m, n := measuredGrid(rng, axes)
			run(a, m, n, []int{0, 1, 9, math.MaxInt}[i%4])
			if i < 4 {
				a, m, n = planted(rng, axes, 3, 5)
				run(a, m, n, i*5)
			}
		}
	}
	run(starExample(true), 24, 24, 0)
	run(capacityExample(3), 72, 72, 9)
	run([]int64{1, 2, 2, 4}, 2, 2, 0)
	run([]int64{math.MinInt64, -1, -3, -1}, 2, 2, 1)
	run(extremal(4), 16, 16, 0)
	t.Log("inputs", tests, "legal path/order pairs", total, "wins across both objectives", wins)
	if wins == 0 {
		t.Fatal("no joint improvements")
	}
	if _, err := CompileJoint(nil, 1, 1, StorageFirst, 0); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := CompileJoint(nil, 1, 1, OperationsFirst, -1); err != ErrExtra {
		t.Fatal(err)
	}
	if _, err := CompileJoint(nil, 1, 1, 5, 0); err != ErrObjective {
		t.Fatal(err)
	}
}

func mixedMatrix() []int64 {
	const n = 27
	f := [n]int{2: 1, 8: 2, 18: 1, 20: 1, 24: 2}
	a := make([]int64, n*n)
	for i := range n {
		for j := range n {
			h := f[j]
			for b := 1; b < n; b *= 3 {
				h += 4 - 2*int(abs(int64(i/b%3-j/b%3)))
			}
			a[i*n+j] = 1 << h
		}
	}
	return a
}

// Fix the row-first normalization. Optimizing order, even if allowed
// either uniform direction, misses a 72-byte saving on that core.
func TestMixedOnly(t *testing.T) {
	const n = 27
	a := mixedMatrix()
	v, _ := source(a, n, n)
	labels, _ := unitSide(n)
	l := Layout{n, n, []Axis{{3, 3}, {3, 3}, {3, 3}}, labels, labels}
	for _, seq := range [][]int{{0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}} {
		h := permute(l, seq)
		_, d := strip(v, h)
		cost, _ := scanPrices(t, d, h)
		want := uint64(1107)
		if seq[1] == 1 {
			want = 1035
		}
		x := cost[0][0][0] + cost[1][0][0] + cost[2][0][0]
		y := cost[0][0][1] + cost[1][1][1] + cost[2][1][0]
		if z, _ := scanBits(cost); x != 1107 || y != 1107 || z != want {
			t.Fatal(seq, cost, x, y, z)
		}
	}
	p, err := CompileJoint(a, n, n, StorageFirst, 0)
	if err != nil {
		t.Fatal(err)
	}
	s := p.Stats()
	if s.Coefficients != 126 || s.IndexBytes != 27 || s.Multiplies != 297 || s.Additions != 162 || p.WorkLen() != 30 {
		t.Fatal(s)
	}
	checkPaths(t, a, n, n, p)
	checkApplication(t, a, n, n, rand.New(rand.NewPCG(223, 23)), p)
	t.Log(p.Steps(), s)
}
