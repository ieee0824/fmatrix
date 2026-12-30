package main

import (
	"math"
	"math/big"
	"math/bits"
	"slices"
	"testing"
)

// A direct verifier for integer words. Neither model uses the planner:
// try both signs on an arbitrary subset, then compare with a canonical
// record formed by scanning the rows of an entire permutation.
func prefixCompatible(x, y []int64, mask, groups int, signs bool) bool {
	for _, sign := range []int64{1, -1} {
		if sign < 0 && !signs {
			break
		}
		var shift int64
		if groups == 1 && mask != 0 {
			j := bits.TrailingZeros(uint(mask))
			shift = x[j] - sign*y[j]
		}
		ok := true
		for j := range x {
			if mask&(1<<j) != 0 && x[j] != sign*y[j]+shift {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func prefixRank(x []int64, mask, groups int, signs bool) int {
	if mask == 0 {
		return 0
	}
	var shift int64
	if groups == 1 {
		shift = x[bits.TrailingZeros(uint(mask))]
	}
	if signs {
		for j, a := range x {
			if mask&(1<<j) != 0 && a-shift != shift-a {
				return groups + 1
			}
		}
	}
	return groups
}

func prefixWord(x []int64, order []int, groups int, signs bool) []int64 {
	var shift int64
	if groups == 1 {
		shift = x[order[0]]
	}
	y := make([]int64, len(x))
	var neg, fixed bool
	for h, j := range order {
		v := x[j] - shift
		if signs && !fixed && v != -v {
			neg, fixed = v < 0, true
		}
		if neg {
			v = -v
		}
		y[h] = v
	}
	return y
}

func prefixChoose(n, k int) int {
	v := 1
	for j := 1; j <= k; j++ {
		v = v * (n + 1 - j) / j
	}
	return v
}

type prefixCell struct {
	members, rank int
	bound         float64
}

// Check both ways of freezing one row in the entropy integral. The
// integral of p^a(1-p)^(m-1-a) is 1/(m*choose(m-1,a)).
func prefixVerify(t *testing.T, groups int, signs bool) {
	t.Helper()
	const z int64 = -1 << 63
	x := [][]int64{
		{0, 0, 0, 0, 0, 0}, {1, 1, 1, 1, 1, 1}, {z, 0, z, 0, z, 0},
		{1, -4, 7, 1, z, 0}, {-1, 4, -7, -1, z, 0},
		{3, -2, 9, 3, z + 2, 2}, {-5, -2, 9, 3, z + 2, 2}, {1, 0, -1, 0, 1, 0},
	}
	m, n := len(x[0]), len(x)
	size := 1 << m
	cells := make([][]prefixCell, size)
	for mask := range cells {
		cells[mask] = make([]prefixCell, n)
		for i, a := range x {
			c := &cells[mask][i]
			c.rank = prefixRank(a, mask, groups, signs)
			for j, b := range x {
				if prefixCompatible(a, b, mask, groups, signs) {
					c.members |= 1 << j
				}
			}
		}
	}
	for mask := range cells {
		for i := range x {
			c := &cells[mask][i]
			count := bits.OnesCount(uint(c.members))
			for j := 0; j < m; j++ {
				q := cells[mask|(1<<j)][i]
				left := bits.OnesCount(uint(q.members))
				b := 1 - float64(left)/float64(count)
				if q.rank > c.rank {
					b = 1
				}
				change := math.Log(float64(count)/float64(left)) + float64(q.rank-c.rank)
				if q.members&^c.members != 0 || b > change+1e-12 {
					t.Fatal("non-monotone prefix", mask, i, j)
				}
				c.bound += b
			}
		}
	}
	limit := math.Log(float64(n)) + float64(groups)
	if signs {
		limit++
	}
	for i := range x {
		for j := 0; j < m; j++ {
			var hit, miss float64
			for mask := range cells {
				if mask&(1<<j) != 0 {
					continue
				}
				integral := 1 / float64(m*prefixChoose(m-1, bits.OnesCount(uint(mask))))
				hit += integral * cells[mask|(1<<j)][i].bound
				miss += integral * cells[mask][i].bound
			}
			if hit > limit+1e-10 || miss > limit+1+1e-10 {
				t.Fatal("conditional integral", i, j, hit, miss, limit)
			}
		}
	}
	orders := 0
	var visit func([]int, int)
	visit = func(order []int, remain int) {
		if remain != 0 {
			for j := 0; j < m; j++ {
				if remain&(1<<j) != 0 {
					visit(append(order, j), remain^(1<<j))
				}
			}
			return
		}
		orders++
		y := make([][]int64, n)
		for i := range x {
			y[i] = prefixWord(x[i], order, groups, signs)
		}
		mask := 0
		for k := 0; k <= m; k++ {
			for i := range x {
				c := cells[mask][i]
				sum := 0
				for j := range x {
					same := c.members&(1<<j) != 0
					if slices.Equal(y[i][:k], y[j][:k]) != same {
						t.Fatalf("g=%d signs=%v mask=%d pair=%d,%d", groups, signs, mask, i, j)
					}
					if same {
						for h := range order {
							if y[i][h] != y[j][h] {
								sum++
							}
						}
					}
				}
				if float64(sum) > float64(bits.OnesCount(uint(c.members)))*c.bound+1e-9 {
					t.Fatal("mean distance exceeds closure bound", mask, i, sum, c)
				}
			}
			if k < m {
				mask |= 1 << order[k]
			}
		}
	}
	visit(nil, size-1)
	if orders != 720 {
		t.Fatal("permutations", orders)
	}
}

func TestPrefixClosure(t *testing.T) {
	for _, groups := range []int{0, 1} {
		for _, signs := range []bool{true, false} {
			prefixVerify(t, groups, signs)
		}
	}
}

// The square family has 2^k columns. Store only the bit coordinate
// index and each column's private row, if present. Vertex n is zero.
type prefixGrid struct {
	k, n                   int
	weight, owner, private []int
}

func prefixSquare(k int) prefixGrid {
	n := 1 << k
	g := prefixGrid{k, n, make([]int, n+1), make([]int, n), make([]int, n+1)}
	for i := range g.owner {
		g.owner[i] = -1
	}
	row := k
	for v := 0; v < n; v++ {
		g.weight[v] = bits.OnesCount(uint(v))
		g.private[v] = n
		if g.weight[v] <= k-2 {
			g.owner[row], g.private[v] = v, row
			row++
		}
	}
	if row != n-1 {
		panic("private rows")
	}
	g.private[n] = n
	return g
}

// Translate the two actual symbols 1,2 to 0,1. A constant column
// used as the virtual root has normalized word zero.
func (g prefixGrid) bit(v, i int) int {
	if v == g.n {
		return 0
	}
	if i < g.k {
		return (v >> i) & 1
	}
	if g.owner[i] == v {
		return 1
	}
	return 0
}

func (g prefixGrid) distance(a, b int) int {
	if a == g.n {
		a, b = b, a
	}
	d := g.weight[a]
	if b != g.n {
		d = g.weight[a^b]
	}
	if g.private[a] != g.n {
		d++
	}
	if g.private[b] != g.n {
		d++
	}
	return d
}

type prefixEdge struct{ u, v, orbit, normal int }

// Check the two possible signs by direct mode counts, independently
// of the closed formula. Only used on the small complete graphs.
func (g prefixGrid) direct(a, b int) int {
	best := 0
	for _, sign := range []int{1, -1} {
		var freq [4]int
		for i := 0; i < g.n; i++ {
			j := 1 + g.bit(a, i) - sign*g.bit(b, i)
			freq[j]++
			best = max(best, freq[j])
		}
	}
	return g.n - best
}

func prefixMST(n int, edges []prefixEdge, normalized bool) int {
	cost := func(e prefixEdge) int {
		if normalized {
			return e.normal
		}
		return e.orbit
	}
	slices.SortFunc(edges, func(a, b prefixEdge) int { return cost(a) - cost(b) })
	parent := make([]int, n+1)
	for i := range parent {
		parent[i] = i
	}
	root := func(v int) int {
		for v != parent[v] {
			parent[v] = parent[parent[v]]
			v = parent[v]
		}
		return v
	}
	sum, used := 0, 0
	for _, e := range edges {
		a, b := root(e.u), root(e.v)
		if a != b {
			parent[b] = a
			sum += cost(e)
			used++
		}
	}
	if used != n {
		panic("disconnected prefix graph")
	}
	return sum
}

func (g prefixGrid) pass(t *testing.T, draw func() uint32) []prefixEdge {
	t.Helper()
	n := g.n
	order := make([]int, n)
	for j := range order {
		order[j] = j
	}
	for j := n - 1; j > 0; j-- {
		h := int(uint64(draw()) * uint64(j+1) >> 32)
		order[j], order[h] = order[h], order[j]
	}
	position := make([]int, n+1)
	position[n] = n
	var data []int
	for j, i := range order {
		position[i] = j
		if i < g.k {
			data = append(data, i)
		}
	}
	cols := make([]int, n+1)
	pivot := make([]int, n+1)
	for v := range cols {
		cols[v] = v
		pivot[v] = g.bit(v, order[0])
	}
	// Common pivots: scan only the bit rows and the two private rows.
	// Opposite pivots: the first equal input bit separates the records.
	slices.SortFunc(cols, func(a, b int) int {
		if a == b {
			return 0
		}
		at := n
		if pivot[a] == pivot[b] {
			at = min(position[g.private[a]], position[g.private[b]])
			for _, i := range data {
				if position[i] >= at {
					break
				}
				if g.bit(a, i) != g.bit(b, i) {
					at = position[i]
					break
				}
			}
		} else {
			for j, i := range order {
				if g.bit(a, i) == g.bit(b, i) {
					at = j
					break
				}
			}
		}
		if at == n {
			panic("equal canonical columns")
		}
		return (g.bit(a, order[at]) ^ pivot[a]) - (g.bit(b, order[at]) ^ pivot[b])
	})
	out := make([]prefixEdge, n)
	for j, a := range cols[:n] {
		b := cols[j+1]
		d := g.distance(a, b)
		h := d
		if pivot[a] != pivot[b] {
			h = n - d
		}
		if g.k <= 8 {
			check, first := 0, 0
			for _, i := range order {
				u, v := g.bit(a, i)^pivot[a], g.bit(b, i)^pivot[b]
				if u != v {
					check++
					if first == 0 {
						first = v - u
					}
				}
			}
			if check != h || first != 1 {
				t.Fatalf("k=%d pair=%d,%d h=%d direct=%d order=%d", g.k, a, b, h, check, first)
			}
		}
		out[j] = prefixEdge{a, b, d, h}
	}
	return out
}

func TestPrefixSquare(t *testing.T) {
	// For each k, start a fresh deterministic stream. Sum over the 32
	// individual paths, then over their 16 consecutive pairs. The two
	// weights are exact refits and unrefitted canonical search weights.
	for _, test := range []struct {
		k, optimum int
		totals     [4]int
	}{
		{4, 28, [4]int{1535, 1835, 615, 647}},
		{6, 157, [4]int{8002, 9800, 3156, 3164}},
		{8, 714, [4]int{36537, 44355, 14387, 14391}},
		{10, 2995, [4]int{165071, 197375, 63210, 63218}},
		{12, 12184, [4]int{717688, 848290, 272717, 272729}},
		{14, 49017, [4]int{3122758, 3646492, 1162222, 1162231}},
	} {
		k := test.k
		if testing.Short() && k > 8 {
			continue
		}
		g := prefixSquare(k)
		if test.optimum != 3*g.n-3*k-2-k*(k-1)/2 {
			t.Fatal("optimum formula", k)
		}
		if k <= 8 {
			var complete []prefixEdge
			for a := 0; a <= g.n; a++ {
				for b := 0; b < a; b++ {
					d := g.direct(a, b)
					if d != g.distance(a, b) {
						t.Fatal("orbit distance", k, a, b)
					}
					complete = append(complete, prefixEdge{a, b, d, 0})
				}
			}
			if got := prefixMST(g.n, complete, false); got != test.optimum {
				t.Fatalf("k=%d complete=%d want=%d", k, got, test.optimum)
			}
		}
		state := uint32(4723)
		draw := func() uint32 {
			state += 0x6D2B79F5
			v := state
			v = (v ^ (v >> 15)) * (v | 1)
			v ^= v + (v^(v>>7))*(v|61)
			return v ^ (v >> 14)
		}
		var totals [4]int
		for r := 0; r < 16; r++ {
			edges := append(g.pass(t, draw), g.pass(t, draw)...)
			for _, e := range edges {
				totals[0] += e.orbit
				totals[1] += e.normal
			}
			totals[2] += prefixMST(g.n, edges, false)
			totals[3] += prefixMST(g.n, edges, true)
		}
		if totals != test.totals {
			t.Fatalf("k=%d got %v want %v", k, totals, test.totals)
		}
		t.Logf("k=%d n=%d optimum=%d one-pass sums=%v two-pass sums=%v",
			k, g.n, test.optimum, totals[:2], totals[2:])
	}
}

// The original 2^k columns have L private rows each. The remaining
// columns make this a square matrix without losing the hard vertices.
// Number the private rows of each column from zero. When balanced,
// every triple uses baselines 1,2,1 with the other symbol in its
// distinguished row. Their three elimination coefficients sum to zero.
func prefixPad(k, copies, extra int, balanced bool) [][]int {
	n := 1 << k
	firstDummy := k + n*copies
	p := firstDummy + copies + extra
	x := make([][]int, p+1)
	for j := range x {
		x[j] = make([]int, p)
	}
	next := n
	add := func(i int, high bool) {
		base := 1
		if high {
			base = 2
		}
		for h := range x[next] {
			x[next][h] = base
		}
		x[next][i] = 3 - base
		next++
	}
	for j := 0; j < n; j++ {
		for h := range x[j] {
			x[j][h] = 1
		}
		for h := 0; h < k; h++ {
			x[j][h] += (j >> h) & 1
		}
		for a := 0; a < copies; a++ {
			i := k + j*copies + a
			x[j][i] = 2
			if a > 0 || bits.OnesCount(uint(j)) > k-2 {
				add(i, balanced && a%3 == 1)
			}
		}
	}
	for i := firstDummy + 1; i < p; i++ {
		add(i, false)
	}
	if next != p {
		panic("padding width")
	}
	return x
}

// Absolute determinant by fraction-free elimination. Input columns
// omit the virtual root, so this computes the transposed determinant.
func prefixAbsDet(x [][]int) *big.Int {
	n := len(x)
	a := make([][]big.Int, n)
	for i, row := range x {
		a[i] = make([]big.Int, n)
		for j, v := range row {
			a[i][j].SetInt64(int64(v))
		}
	}
	prev := big.NewInt(1)
	var tmp big.Int
	for i := 0; i < n; i++ {
		h := i
		for h < n && a[h][i].Sign() == 0 {
			h++
		}
		if h == n {
			return new(big.Int)
		}
		a[h], a[i] = a[i], a[h]
		for j := i + 1; j < n; j++ {
			for k := i + 1; k < n; k++ {
				tmp.Mul(&a[j][i], &a[i][k])
				c := &a[j][k]
				c.Mul(c, &a[i][i])
				c.Sub(c, &tmp)
				c.Quo(c, prev)
			}
		}
		prev = &a[i][i]
	}
	return new(big.Int).Abs(prev)
}

func TestPrefixPadding(t *testing.T) {
	for _, test := range []struct {
		k, copies, extra, dim, want int
	}{
		{4, 3, 0, 55, 103}, {4, 3, 3, 58, 106},
		{5, 3, 1, 105, 217}, {4, 6, 5, 111, 207},
	} {
		x := prefixPad(test.k, test.copies, test.extra, true)
		p, n := len(x)-1, 1<<test.k
		if p != test.dim || prefixAbsDet(x[:p]).Cmp(big.NewInt(1)) != 0 {
			t.Fatal("dimension or determinant", test)
		}
		var edges []prefixEdge
		for a := 0; a < p; a++ {
			for b := a + 1; b <= p; b++ {
				best := 0
				for _, sign := range []int{-1, 1} {
					var hist [7]int
					for i, v := range x[a] {
						bin := 2 + v - sign*x[b][i]
						hist[bin]++
						best = max(best, hist[bin])
					}
				}
				d := p - best
				switch {
				case b < n:
					if d != bits.OnesCount(uint(a^b))+2*test.copies {
						t.Fatal("original pair", test, a, b, d)
					}
				case a < n:
					if d < bits.OnesCount(uint(a)) {
						t.Fatal("cheap padding", test, a, b, d)
					}
				case b == p:
					if d != 1 {
						t.Fatal("root to padding", test, a, d)
					}
				}
				edges = append(edges, prefixEdge{a, b, d, 0})
			}
		}
		if got := prefixMST(p, edges, false); got != test.want || got > 3*p {
			t.Fatal("padded complete tree", test, got)
		}
	}
	// A constant baseline fails to give a unimodular completion.
	for _, copies := range []int{1, 3} {
		x := prefixPad(4, copies, 0, false)
		if prefixAbsDet(x[:len(x)-1]).Cmp(big.NewInt(int64(copies-1))) != 0 {
			t.Fatal("unbalanced padding", copies)
		}
	}
}
