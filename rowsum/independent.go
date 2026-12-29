package rowsum

import "math/bits"

// A centre is kept if the corresponding value is not used by any
// output. Each occurrence kept instead gives one unit of savings,
// except for the first, which replaces its centre. Within each row
// exactly the crossing (intersecting and incomparable) sets conflict.
type use struct {
	mask uint64
	row  int // -1 for a centre
}

type conflict struct {
	list    []use
	adj     [64]uint64
	centres int
}

func (g *conflict) put(v use) bool {
	n := len(g.list)
	if n >= 64 {
		return false
	}
	for i, w := range g.list {
		x := v.mask & w.mask
		if v.mask == w.mask && (v.row < 0 || w.row < 0) ||
			v.row >= 0 && v.row == w.row && x != 0 && x != v.mask && x != w.mask {
			g.adj[n] |= 1 << i
			g.adj[i] |= 1 << n
		}
	}
	g.list = append(g.list, v)
	return true
}

// Restrict this fallback to at most 64 vertices, including centres.
// A component with little overlap can fit even with many more rows.
// Each two-row intersection or subset visited consumes search credit.
func conflicts(rows []uint64, left *int64) (conflict, bool) {
	var g conflict
	seen := make(map[uint64]bool)
	for i, r := range rows {
		for _, s := range rows[:i] {
			if *left <= 0 {
				return g, false
			}
			*left--
			shared := r & s
			for x := shared; x != 0; x = (x - 1) & shared {
				if *left <= 0 {
					return g, false
				}
				*left--
				if x&(x-1) == 0 || seen[x] {
					continue
				}
				if !g.put(use{x, -1}) {
					return g, false
				}
				seen[x] = true
				g.centres++
				if int64(len(rows)) > *left {
					return g, false
				}
				*left -= int64(len(rows))
				for y, t := range rows {
					if x&t == x && !g.put(use{x, y}) {
						return g, false
					}
				}
			}
		}
	}
	return g, true
}

// Peel a vertex of degree 0 or 1 eagerly. Otherwise take both branches
// at a vertex of maximum residual degree. Failed searches give no
// certificate; they cannot be confused with exact zero savings.
func (g *conflict) independent(left *int64) (uint64, bool) {
	memo := make(map[uint64]uint64)
	var visit func(uint64) (uint64, bool)
	visit = func(rem uint64) (uint64, bool) {
		if rem == 0 {
			return 0, true
		}
		if v, ok := memo[rem]; ok {
			return v, true
		}
		if *left <= 0 {
			return 0, false
		}
		*left--
		at, d := -1, -1
		for q := rem; q != 0; q &= q - 1 {
			i := bits.TrailingZeros64(q)
			z := bits.OnesCount64(g.adj[i] & rem)
			if z <= 1 {
				at, d = i, z
				break
			}
			if z > d {
				at, d = i, z
			}
		}
		bit := uint64(1) << at
		u := rem &^ bit
		take, ok := visit(u &^ g.adj[at])
		if !ok {
			return 0, false
		}
		take |= bit
		if d > 1 {
			skip, ok := visit(u)
			if !ok {
				return 0, false
			}
			if bits.OnesCount64(skip) > bits.OnesCount64(take) {
				take = skip
			}
		}
		memo[rem] = take
		return take, true
	}
	return visit((uint64(1) << len(g.list)) - 1)
}

// The first request for a set fixes its decomposition. Subsequent
// requests can reuse it even if a different local partition was chosen.
// Recursing from the outputs prevents discarded alternatives going live.
func (g *conflict) program(rows []uint64, k int, chosen uint64) circuit {
	c := start(len(rows), k)
	selected := make([]uint64, len(rows))
	for i, v := range g.list {
		if v.row >= 0 && chosen>>i&1 != 0 {
			selected[v.row] |= 1 << i
		}
	}
	saved := bits.OnesCount64(chosen) - g.centres
	seen := make(map[uint64]id)
	var build func(int, uint64) id
	build = func(y int, x uint64) id {
		if x == 0 {
			return 0
		}
		if x&(x-1) == 0 {
			return id(1 + bits.TrailingZeros64(x))
		}
		if v := seen[x]; v != 0 {
			return v
		}
		left := x
		var result id
		for left != 0 {
			var child uint64
			for z := selected[y]; z != 0; z &= z - 1 {
				u := g.list[bits.TrailingZeros64(z)].mask
				if u != x && u&left == u && u > child {
					child = u
				}
			}
			if child == 0 {
				child = left & -left
			}
			result = c.add(result, build(y, child))
			left &^= child
		}
		seen[x] = result
		return result
	}
	for y, x := range rows {
		c.out[y] = build(y, x)
		c.lower += max(0, bits.OnesCount64(x)-1)
	}
	c.lower -= saved
	if c.lower != len(c.sums) {
		panic("rowsum: inconsistent conflict certificate")
	}
	return c
}

// As for transpose(), the caller supplies a residual with no isolated
// vertices. Stop when the chosen orientation exceeds the mask limit.
func exactConflict(a relation, rev bool, left *int64) (circuit, bool) {
	m, k := a.rows, a.cols
	if rev {
		m, k = k, m
	}
	if k > 64 || *left <= 0 {
		return circuit{}, false
	}
	rows := make([]uint64, m)
	for _, e := range a.edges {
		y, x := e.row, e.col
		if rev {
			y, x = x, y
		}
		rows[y] |= 1 << x
	}
	g, ok := conflicts(rows, left)
	if !ok {
		return circuit{}, false
	}
	v, ok := g.independent(left)
	if !ok {
		return circuit{}, false
	}
	c := g.program(rows, k, v)
	if rev {
		c = c.transpose()
	}
	return c, true
}
