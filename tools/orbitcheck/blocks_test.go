package main

import (
	"math/big"
	"testing"
)

// Small rational oracle. Zero rows and zero columns keep their shape.
// Never copy a nonzero big.Rat by value.
type blockMatrix struct {
	m, n int
	data []big.Rat
}

func blockNew(m, n int, values ...int64) blockMatrix {
	if len(values) != 0 && len(values) != m*n {
		panic("block dimensions")
	}
	a := blockMatrix{m, n, make([]big.Rat, m*n)}
	for i, v := range values {
		a.data[i].SetInt64(v)
	}
	return a
}

func (a blockMatrix) blockAt(i, j int) *big.Rat { return &a.data[i*a.n+j] }

func blockCopy(dst blockMatrix, i, j int, a blockMatrix) {
	for u := range a.m {
		for v := range a.n {
			dst.blockAt(i+u, j+v).Set(a.blockAt(u, v))
		}
	}
}

func blockCols(a, b blockMatrix) blockMatrix {
	if a.m != b.m {
		panic("block rows")
	}
	c := blockNew(a.m, a.n+b.n)
	blockCopy(c, 0, 0, a)
	blockCopy(c, 0, a.n, b)
	return c
}

func blockRows(a blockMatrix, order []int) blockMatrix {
	c := blockNew(len(order), a.n)
	for i, u := range order {
		for j := range a.n {
			c.blockAt(i, j).Set(a.blockAt(u, j))
		}
	}
	return c
}

func blockTranspose(a blockMatrix) blockMatrix {
	c := blockNew(a.n, a.m)
	for i := range a.m {
		for j := range a.n {
			c.blockAt(j, i).Set(a.blockAt(i, j))
		}
	}
	return c
}

func blockAdd(a, b blockMatrix, sign int) blockMatrix {
	if a.m != b.m || a.n != b.n {
		panic("block addition")
	}
	c := blockNew(a.m, a.n)
	for i := range c.data {
		if sign < 0 {
			c.data[i].Sub(&a.data[i], &b.data[i])
		} else {
			c.data[i].Add(&a.data[i], &b.data[i])
		}
	}
	return c
}

func blockMul(a, b blockMatrix) blockMatrix {
	if a.n != b.m {
		panic("block product")
	}
	c := blockNew(a.m, b.n)
	var term big.Rat
	for i := range a.m {
		for j := range b.n {
			dst := c.blockAt(i, j)
			for k := range a.n {
				term.Mul(a.blockAt(i, k), b.blockAt(k, j))
				dst.Add(dst, &term)
			}
		}
	}
	return c
}

func blockRowEqual(a, b blockMatrix, i int) bool {
	for j := range a.n {
		if a.blockAt(i, j).Cmp(b.blockAt(i, j)) != 0 {
			return false
		}
	}
	return true
}

func blockDistance(a, b blockMatrix) int {
	if a.m != b.m || a.n != b.n {
		panic("block distance")
	}
	h := 0
	for i := range a.m {
		if !blockRowEqual(a, b, i) {
			h++
		}
	}
	return h
}

// The pivot columns are the greedy independent column indices of a.
// Return the transformed matrix as well to solve square systems.
func blockReduce(a blockMatrix, width int) (blockMatrix, []int) {
	c := blockNew(a.m, a.n)
	blockCopy(c, 0, 0, a)
	var pivots []int
	var scale, tmp big.Rat
	for j := 0; j < width && len(pivots) < a.m; j++ {
		i := len(pivots)
		row := i
		for row < a.m && c.blockAt(row, j).Sign() == 0 {
			row++
		}
		if row == a.m {
			continue
		}
		pivots = append(pivots, j)
		if row != i {
			for u := range a.n {
				p, q := c.blockAt(i, u), c.blockAt(row, u)
				tmp.Set(p)
				p.Set(q)
				q.Set(&tmp)
			}
		}
		scale.Set(c.blockAt(i, j))
		for u := j; u < a.n; u++ {
			p := c.blockAt(i, u)
			p.Quo(p, &scale)
		}
		for h := range a.m {
			if h == i || c.blockAt(h, j).Sign() == 0 {
				continue
			}
			scale.Set(c.blockAt(h, j))
			for u := j; u < a.n; u++ {
				p := c.blockAt(h, u)
				p.Sub(p, tmp.Mul(&scale, c.blockAt(i, u)))
			}
		}
	}
	return c, pivots
}

func blockIndependent(a blockMatrix) []int {
	_, p := blockReduce(a, a.n)
	return p
}

func blockInv(a blockMatrix) blockMatrix {
	id := blockNew(a.m, a.m)
	for i := range a.m {
		id.blockAt(i, i).SetInt64(1)
	}
	r, p := blockReduce(blockCols(a, id), a.n)
	if a.m != a.n || len(p) != a.n {
		panic("singular block")
	}
	for i := range a.m {
		for j := range a.n {
			id.blockAt(i, j).Set(r.blockAt(i, a.n+j))
		}
	}
	return id
}

type blockFrame struct {
	n, q, t blockMatrix // X = N Q + B T
	rank    int
}

// Two-stage normalization, independent of any streaming echelon code.
// Redundant trend columns are removed only for the square solve. The
// returned T has all original rows. reverse changes the basis completion.
func blockNormal(b, x blockMatrix, order []int, reverse bool) blockFrame {
	columns := blockIndependent(b)
	u := blockTranspose(blockRows(blockTranspose(b), columns))
	p := blockIndependent(blockTranspose(blockRows(u, order)))
	for j, i := range p {
		p[j] = order[i]
	}
	small := blockMul(blockInv(blockRows(u, p)), blockRows(x, p))
	t := blockNew(b.n, x.n)
	for i, original := range columns {
		for j := range x.n {
			t.blockAt(original, j).Set(small.blockAt(i, j))
		}
	}
	c := blockAdd(x, blockMul(b, t), -1)
	extend := blockNew(x.m+x.n, x.n)
	blockCopy(extend, 0, 0, blockRows(c, order))
	for i := range x.n {
		j := i
		if reverse {
			j = x.n - 1 - i
		}
		extend.blockAt(x.m+i, j).SetInt64(1)
	}
	k := blockIndependent(blockTranspose(extend))
	q := blockRows(extend, k)
	rank := 0
	for _, i := range k {
		if i < x.m {
			rank++
		}
	}
	return blockFrame{blockMul(c, blockInv(q)), q, t, rank}
}

func blockOrders(m int, visit func([]int)) {
	order := make([]int, m)
	for j := range m {
		order[j] = j
	}
	var enumerate func(int)
	enumerate = func(k int) {
		if k == m {
			visit(order)
			return
		}
		for j := k; j < m; j++ {
			order[k], order[j] = order[j], order[k]
			enumerate(k + 1)
			order[k], order[j] = order[j], order[k]
		}
	}
	enumerate(0)
}

func blockExample() (blockMatrix, []blockMatrix) {
	b := blockNew(5, 2, 0, 0, 1, 0, 2, 0, 0, 1, 1, 1)
	x := blockNew(5, 3, 1, 1, 1, 2, 0, 1, 4, 1, 4, 0, 3, 1, 4, 4, 2)
	h := blockNew(3, 3, 1, 2, 0, 0, 1, 1, 1, 0, 1)
	g := blockNew(2, 3, 0, -2, 0, 0, 0, 2)
	g.blockAt(0, 0).SetFrac64(1, 2)
	g.blockAt(1, 1).SetFrac64(-1, 3)
	trend := blockMul(b, g)
	y := blockAdd(blockMul(x, h), trend, 1)
	z := blockNew(5, 3)
	blockCopy(z, 0, 0, x)
	z.blockAt(4, 2).SetFrac64(7, 3)
	one := blockMul(blockNew(5, 1, 1, 2, 4, -3, 1), blockNew(1, 3, 1, -2, 3))
	return b, []blockMatrix{blockNew(5, 3), x, y, z, trend, blockAdd(one, trend, 1)}
}

// Determine exact agreement on every subset without choosing frames.
// Two restrictions agree after some allowed transform precisely when
// [B X], [B Y] and [B X Y] have the same restricted column rank.
type blockPair struct {
	x, y, distance, rank, best, sum int
	ok                              []bool
}

func blockPairOracle(b, x, y blockMatrix) blockPair {
	m := b.m
	p := blockPair{ok: make([]bool, 1<<m), distance: m + 1, best: m + 1}
	bx, by := blockCols(b, x), blockCols(b, y)
	both := blockCols(bx, y)
	for mask := range p.ok {
		var rows []int
		for j := range m {
			if mask&(1<<j) != 0 {
				rows = append(rows, j)
			}
		}
		r := len(blockIndependent(blockRows(both, rows)))
		if r != len(blockIndependent(blockRows(bx, rows))) || r != len(blockIndependent(blockRows(by, rows))) {
			continue
		}
		p.ok[mask] = true
		if d := m - len(rows); d < p.distance || (d == p.distance && r < p.rank) {
			p.distance, p.rank = d, r
		}
	}
	return p
}

// Recurrence in ORBIT_BLOCKS.md. No floating-point comparisons.
func blockBound(m, r, e, s int) *big.Rat {
	f := new(big.Rat)
	for j := s - 1; j >= 0; j-- {
		f.Mul(f, big.NewRat(int64(m-e-j), int64(m-j)))
		f.Add(f, big.NewRat(int64(e*(m-e-max(j, r))), int64(m-j)))
	}
	return f.Add(f, big.NewRat(int64(e), 1))
}

func TestBlockPrefixAndRank(t *testing.T) {
	b, items := blockExample()
	// A residual pivot occurs before both trend pivots and another
	// one between them. The final normalized row is 2e1 - e2.
	order := []int{0, 1, 2, 3, 4}
	want := blockNew(5, 3, 1, 0, 0, 0, 0, 0, 0, 1, 0, 0, 0, 0, 2, -1, 0)
	a, c := blockNormal(b, items[1], order, false), blockNormal(b, items[1], order, true)
	if blockDistance(a.n, want) != 0 || blockDistance(a.q, c.q) == 0 {
		t.Fatal("late trend pivot or completion")
	}
	for stop := 0; stop <= b.m; stop++ {
		rows := order[:stop]
		prefix := blockNormal(blockRows(b, rows), blockRows(items[1], rows), rows, true)
		if blockDistance(prefix.n, blockRows(a.n, rows)) != 0 {
			t.Fatal("prefix changed after extension", stop)
		}
	}
	redundant := blockCols(b, blockMul(b, blockNew(2, 1, 2, -3)))
	var pairs []blockPair
	for i, x := range items {
		for j, y := range items[:i] {
			p := blockPairOracle(b, x, y)
			p.x, p.y = i, j
			pairs = append(pairs, p)
		}
	}
	orders := 0
	blockOrders(b.m, func(order []int) {
		orders++
		f := make([]blockFrame, len(items))
		for i, x := range items {
			u := blockNormal(b, x, order, false)
			v := blockNormal(redundant, x, order, true)
			if u.rank != [...]int{0, 2, 2, 3, 0, 1}[i] || u.rank != v.rank || blockDistance(u.n, v.n) != 0 {
				t.Fatal("completion or rank", i, u.rank, v.rank, order)
			}
			if blockDistance(x, blockAdd(blockMul(v.n, v.q), blockMul(redundant, v.t), 1)) != 0 {
				t.Fatal("rational reconstruction", i, order)
			}
			f[i] = u
		}
		if blockDistance(f[1].n, f[2].n) != 0 || blockDistance(f[0].n, f[4].n) != 0 {
			t.Fatal("orbit invariance", order)
		}
		for i := range pairs {
			p := &pairs[i]
			d, mask := 0, 0
			for _, j := range order {
				mask |= 1 << j
				if !blockRowEqual(f[p.x].n, f[p.y].n, j) {
					d++
				}
				if (d == 0) != p.ok[mask] {
					t.Fatal("incompatible prefix", p.x, p.y, order, mask)
				}
			}
			p.best = min(p.best, d)
			p.sum += d
		}
	})
	if orders != 120 {
		t.Fatal(orders)
	}
	for _, p := range pairs {
		avg := big.NewRat(int64(p.sum), int64(orders))
		if p.best != p.distance || p.rank < 2 || avg.Cmp(blockBound(5, 2, p.distance, p.rank)) > 0 {
			t.Fatal("orbit distance or finite bound", p, avg)
		}
	}
}

// A finite-size equality family over Q. The last e rows are zero in
// both B and X, and nonzero in Y. Read the first exceptional position
// directly from the permutation before computing any normal forms.
func TestBlockFiniteBound(t *testing.T) {
	for _, tc := range [][5]int{
		// m, e, r, w, sum over all orders
		{5, 1, 1, 2, 312}, {6, 1, 2, 3, 2160}, {6, 2, 1, 2, 3024},
		{5, 2, 0, 2, 456}, {5, 2, 2, 3, 348}, {5, 2, 3, 2, 240},
	} {
		m, e, r, w := tc[0], tc[1], tc[2], tc[3]
		s := min(m-e, r+w)
		b, x, y := blockNew(m, r), blockNew(m, w), blockNew(m, w)
		for i := 0; i < m-e; i++ {
			v := int64(1)
			for j := range s {
				v *= int64(w + 1 + i)
				if j < r {
					b.blockAt(i, j).SetInt64(v)
				} else {
					x.blockAt(i, j-r).SetInt64(v)
				}
			}
		}
		blockCopy(y, 0, 0, x)
		for i := m - e; i < m; i++ {
			y.blockAt(i, max(0, s-r-1)).SetInt64(1)
		}
		if p := blockPairOracle(b, x, y); p.distance != e || p.rank != s {
			t.Fatal("witness parameters", tc, p)
		}
		n, sum := 0, 0
		blockOrders(m, func(order []int) {
			j := 0
			for order[j] < m-e {
				j++
			}
			want := e
			if j < s {
				want += m - e - max(j, r)
			}
			u, v := blockNormal(b, x, order, false), blockNormal(b, y, order, true)
			h := blockDistance(u.n, v.n)
			if h != want {
				t.Fatal("finite witness", tc, order, h, want)
			}
			sum += h
			n++
		})
		if sum != tc[4] || big.NewRat(int64(sum), int64(n)).Cmp(blockBound(m, r, e, s)) != 0 {
			t.Fatal("finite expectation", tc, n, sum)
		}
	}
}

type blockEdge struct {
	h, g, delta blockMatrix
}

func blockConnect(parent, child blockFrame) blockEdge {
	h := blockMul(blockInv(parent.q), child.q)
	g := blockAdd(child.t, blockMul(parent.t, h), -1)
	d := blockMul(blockAdd(child.n, parent.n, -1), child.q)
	return blockEdge{h, g, d}
}

func blockReverse(e blockEdge) blockEdge {
	h := blockInv(e.h)
	minus := blockAdd(blockNew(h.m, h.n), h, -1)
	return blockEdge{h, blockMul(e.g, minus), blockMul(e.delta, minus)}
}

func TestBlockMixedTree(t *testing.T) {
	b, items := blockExample()
	parent := []int{-1, 0, 1, 1, 2, 3}
	edges := make([]blockEdge, len(items))
	noncommuting := 0
	for v := 1; v < len(items); v++ {
		u := parent[v]
		order := make([]int, b.m)
		for j := range order {
			order[j] = (j + v) % b.m
		}
		p := blockNormal(b, items[u], order, true)
		q := blockNormal(b, items[v], order, false)
		e := blockConnect(p, q)
		back := blockReverse(blockConnect(q, p))
		if blockDistance(e.h, back.h)+blockDistance(e.g, back.g)+blockDistance(e.delta, back.delta) != 0 {
			t.Fatal("reverse edge", u, v)
		}
		if blockDistance(e.h, blockMul(q.q, blockInv(p.q))) != 0 {
			noncommuting++
		}
		got := blockAdd(blockAdd(blockMul(items[u], e.h), blockMul(b, e.g), 1), e.delta, 1)
		if blockDistance(items[v], got) != 0 || blockDistance(e.delta, items[0]) != blockDistance(q.n, p.n) {
			t.Fatal("edge or support", u, v)
		}
		edges[v] = e
	}
	if noncommuting == 0 {
		t.Fatal("fixture cannot detect inverse order")
	}
	for _, width := range []int{1, 3} {
		z := make([]blockMatrix, len(items))
		want := blockNew(b.m, width)
		for v, item := range items {
			z[v] = blockNew(item.n, width)
			if v == 0 {
				continue
			}
			for i := range item.n {
				for j := range width {
					z[v].blockAt(i, j).SetFrac64(int64(5*v+2*i-4*j-7), int64(i+j+1))
				}
			}
			want = blockAdd(want, blockMul(item, z[v]), 1)
		}
		rows, trend := blockNew(b.m, width), blockNew(b.n, width)
		for v := len(items) - 1; v > 0; v-- {
			u, e := parent[v], edges[v]
			z[u] = blockAdd(z[u], blockMul(e.h, z[v]), 1)
			trend = blockAdd(trend, blockMul(e.g, z[v]), 1)
			rows = blockAdd(rows, blockMul(e.delta, z[v]), 1)
		}
		got := blockAdd(rows, blockMul(b, trend), 1)
		if blockDistance(want, got) != 0 || got.blockAt(0, 0).Cmp(big.NewRat(323, 6)) != 0 {
			t.Fatal("mixed-frame tree product", width)
		}
	}
}
