package rowfrontier

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/roworder"
)

// Count fields independently of the planner or the Kruskal relaxation.
func step(a, b []uint16, start bool) Cost {
	left := make(map[uint16]bool, len(a))
	for _, v := range a {
		left[v] = true
	}
	x, y := len(a), len(b)
	for _, v := range b {
		if left[v] {
			x--
			y--
		}
	}
	var cost Cost
	cost.Bytes = 4
	if start {
		d := int64(len(b))
		cost.Reads = d
		cost.Loop = 15
		if d > 0 {
			cost.Relaxed = d - 1
			cost.Loop = 6 + 9*d
			if d == 1 {
				cost.Loop++
			}
			if d >= 32768 {
				cost.Loop += 5
				cost.Bytes += 2
			}
		}
	} else {
		cost.Reads = int64(x + y)
		cost.Relaxed = cost.Reads
		cost.Loop = 15 + 9*cost.Reads
		if x > 127 || y > 255 || (x == 127 && y >= 254) {
			cost.Loop += 5
			if y == 0 {
				cost.Loop++
			}
			cost.Bytes += 4
		}
	}
	cost.Joint = 2*cost.Reads + cost.Relaxed
	cost.Bytes += 2 * cost.Reads
	return cost
}

func plus(a, b Cost) Cost {
	return Cost{a.Reads + b.Reads, a.Relaxed + b.Relaxed, a.Joint + b.Joint, a.Loop + b.Loop, a.Bytes + b.Bytes}
}

func minCost(a, b Cost) Cost {
	return Cost{min(a.Reads, b.Reads), min(a.Relaxed, b.Relaxed), min(a.Joint, b.Joint), min(a.Loop, b.Loop), min(a.Bytes, b.Bytes)}
}

// Once an order is fixed, restart choices are independent, including
// at empty and duplicate rows. Each objective takes its own minimum.
func oracle(rows [][]uint16) Cost {
	n := len(rows)
	c := make([][]Cost, n+1)
	allEmpty := true
	for i := range c {
		c[i] = make([]Cost, n)
		for j, b := range rows {
			allEmpty = allEmpty && len(b) == 0
			c[i][j] = step(nil, b, true)
			if i < n {
				c[i][j] = minCost(c[i][j], step(rows[i], b, false))
			}
		}
	}
	if allEmpty {
		return Cost{}
	}
	const inf = math.MaxInt64
	want := Cost{inf, inf, inf, inf, inf}
	var walk func(int, int, Cost)
	walk = func(mask, prev int, cost Cost) {
		if mask == 0 {
			want = minCost(want, cost)
			return
		}
		for m := mask; m > 0; m &= m - 1 {
			i := bits.TrailingZeros(uint(m))
			walk(mask^1<<i, i, plus(cost, c[prev][i]))
		}
	}
	walk(1<<n-1, n, Cost{})
	return want
}

func checkBounds(t *testing.T, rows [][]uint16) {
	g := roworder.Build(rows)
	want := oracle(rows)
	fixed := roworder.Fixed(rows, nil, false)
	upper := Count(rows, fixed)
	var actual Cost
	var prev []uint16
	for _, v := range fixed.Visits {
		actual = plus(actual, step(prev, rows[v.Row], v.Start))
		prev = rows[v.Row]
	}
	if want == (Cost{}) {
		actual = Cost{}
	}
	if upper != actual {
		t.Fatalf("cost %+v got %+v", actual, upper)
	}
	report := Analyze(&g, upper, 6)
	zero := Analyze(&g, upper, 0)
	if zero.Plain != report.Plain || zero.Integral != report.Integral || zero.Priced != zero.Integral ||
		zero.Trees != 1 || report.Trees > 19 {
		t.Fatalf("inconsistent sweeps: %+v %+v", report, zero)
	}
	var last Cost
	for _, v := range []Cost{report.Plain, report.Integral, report.Priced, want, upper} {
		if minCost(last, v) != last {
			t.Fatalf("groups %d, bad lower bound %+v vs %+v in %+v, optimum %+v", len(g.Groups), last, v, report, want)
		}
		last = v
	}
	if report.Priced.Covers(upper) && !want.Covers(upper) {
		t.Fatal("false guarantee")
	}
}

func TestRowBoundExhaustive(t *testing.T) {
	// All families of up to five distinct rows including the empty set
	// over four IDs. Row order only breaks ties in the lower bounds.
	palette := [16][]uint16{}
	for i := range palette {
		for j := range 4 {
			if i>>j&1 == 1 {
				palette[i] = append(palette[i], uint16(j))
			}
		}
	}
	checked := 0
	for family := range 1 << 16 {
		if bits.OnesCount(uint(family)) > 5 {
			continue
		}
		var rows [][]uint16
		for code := family; code > 0; code &= code - 1 {
			rows = append(rows, palette[bits.TrailingZeros(uint(code))])
		}
		checkBounds(t, rows)
		checked++
	}
	t.Log("families", checked)
}

func TestRowBoundWithRepeatedAndWideRows(t *testing.T) {
	rng := rand.New(rand.NewPCG(207, 20261226))
	for trial := range 440 {
		rows := make([][]uint16, 1+rng.IntN(7))
		width := 7
		if trial%4 == 0 {
			width = 512
		}
		for i := range rows {
			if i > 0 && rng.IntN(4) == 0 {
				rows[i] = slices.Clone(rows[rng.IntN(i)])
				continue
			}
			var count int
			if width == 512 {
				k := []int{0, 1, 2, 126, 127, 128, 255, 256, 257, 258, 300, 400, 512}
				count = k[rng.IntN(len(k))]
			} else {
				count = rng.IntN(width + 1)
			}
			for _, v := range rng.Perm(width)[:count] {
				rows[i] = append(rows[i], uint16(v))
			}
			slices.Sort(rows[i])
		}
		checkBounds(t, rows)
	}
	ids := make([]uint16, 65535)
	for i := range ids {
		ids[i] = uint16(i)
	}
	checkBounds(t, [][]uint16{nil, ids[:32767], ids[:32768], ids[127:32895], ids, ids[1:2]})
	checkBounds(t, [][]uint16{{0, 2, 3, 5, 6, 8, 9}, {1, 2, 4, 5, 7, 9}, {3, 4, 5, 8, 9}, {6, 7, 8, 9}})
}

func TestPickOrderAndRejections(t *testing.T) {
	base := Cost{Reads: 80, Loop: 240, Bytes: 120}
	best := Cost{Reads: 85, Loop: 242, Bytes: 125}
	a, b, c, d := best, best, best, best
	a.Reads++
	b.Bytes++
	c.Loop++
	d.Bytes = 127
	if base.Pick(d, a, c, b, best) != 4 || base.Pick(d) != -1 || base.Pick() != -1 {
		t.Fatal("selection")
	}
	g := roworder.Build([][]uint16{{1}})
	mustReject(t, func() { Analyze(&g, Cost{}, -1) })
	mustReject(t, func() { Analyze(&g, Cost{}, 4097) })
	mustReject(t, func() { Count([][]uint16{{1}}, roworder.Plan{}) })
	mustReject(t, func() { Count([][]uint16{{1}}, roworder.Plan{Visits: []roworder.Visit{{Start: true}}}) })
	mustReject(t, func() { Count([][]uint16{nil, nil}, roworder.Plan{Visits: []roworder.Visit{{Start: true}, {Row: 0}}}) })
}
