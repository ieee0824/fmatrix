package blockstar

import (
	"fmatrix/internal/mincut"
	"math"
	"math/bits"
)

// StageOptions charges scalar additions and multiplications. When both
// prices vanish, each is priced at one. A non-nil Boundary specifies how
// many factors to apply before scaling each occurrence in Grid.Blocks order.
// With a nil Boundary, PlanStages minimizes the weighted count.
type StageOptions struct {
	Multiply, Add uint32
	Boundary      []int
}

// StagePlan counts kernel work, scaling and actual sums per right column.
// Copies and sign changes at the boundary are free. Dense stages count
// every coefficient. Pools and Cuts describe the optimization only.
type StagePlan struct {
	Boundary                    []int
	Multiplies, Additions, Cost uint64
	Pools, Cuts                 int
}

type checked struct{ bad bool }

func (c *checked) plus(x, y uint64) uint64 {
	if y > math.MaxUint64-x {
		c.bad = true
		return 0
	}
	return x + y
}
func (c *checked) times(x, y uint64) uint64 {
	h, l := bits.Mul64(x, y)
	if h != 0 {
		c.bad = true
		return 0
	}
	return l
}

type pool struct {
	start, end int    // boundary indices
	k, l       uint64 // column and row charges
}

func slopeGE(a, b pool, d []int) bool {
	x, y := d[a.end]-d[a.start], d[b.end]-d[b.start]
	if (x < 0) != (y < 0) {
		return y < 0
	}
	if x < 0 {
		x, y = -y, -x
		a, b = b, a
	}
	lh, ll := bits.Mul64(uint64(x), b.k)
	rh, rl := bits.Mul64(uint64(y), a.k)
	return lh > rh || lh == rh && ll >= rl
}

// Lower convex envelope of (cumulative column charge, width).
// A zero-charge width-one identity can be attached to either neighbor.
func (c *checked) pools(d []int, mul, add uint64) []pool {
	var out []pool
	start := 0
	for i := 1; i < len(d); i++ {
		w, h := uint64(d[i-1]), uint64(d[i])
		m := c.times(c.times(h, w), mul)
		k := c.plus(m, c.times(add, c.times(h, w-1)))
		l := c.plus(m, c.times(add, c.times(w, h-1)))
		if k == 0 && l == 0 {
			continue
		}
		p := pool{start, i, k, l}
		for len(out) != 0 {
			a := out[len(out)-1]
			if !slopeGE(a, p, d) {
				break
			}
			out = out[:len(out)-1]
			p.start = a.start
			p.k = c.plus(a.k, p.k)
			p.l = c.plus(a.l, p.l)
		}
		out = append(out, p)
		start = i
	}
	if len(out) == 0 {
		return []pool{{end: len(d) - 1}}
	}
	out[len(out)-1].end = len(d) - 1
	return out
}

type incident struct {
	id, u, v int // occurrence, column, row
}
type sharing struct {
	edges      []incident
	cols, rows []uint64
}

func (c *checked) graphs(g Grid, kinds int, mul, add uint64) []sharing {
	graph := make([]sharing, kinds)
	cols, rows := map[endpoint]int{}, map[endpoint]int{}
	label := func(table map[endpoint]int, key endpoint, cost *[]uint64, q uint64) int {
		id, seen := table[key]
		if !seen {
			id = len(*cost)
			table[key] = id
			*cost = append(*cost, q-add)
		} else {
			(*cost)[id] = c.plus((*cost)[id], q)
		}
		return id
	}
	for id, e := range g.Blocks {
		f := &graph[e.Kind]
		q := add
		if mag(e.Scale) != 1 {
			q += mul
		}
		u := label(cols, endpoint{e.Kind, e.Col, e.Input}, &f.cols, q)
		v := label(rows, endpoint{e.Kind, e.Row, e.Output}, &f.rows, q)
		f.edges = append(f.edges, incident{id, u, v})
	}
	return graph
}

// For increasing widths, reverse all arcs and exchange terminals.
// This gives the maximal source side in the original network using
// the same minimal-source residual search in both directions.
func (c *checked) solve(s *StagePlan, f sharing, d []int, mul, add uint64) {
	if len(f.edges) == 0 {
		return
	}
	pools := c.pools(d, mul, add)
	s.Pools += len(pools)
	for _, p := range pools {
		delta := d[p.end] - d[p.start]
		up := delta > 0
		left, right := f.cols, f.rows
		if up {
			left, right = right, left
		} else {
			delta = -delta
		}
		capacity := min(p.k, p.l)
		if capacity == 0 {
			if !up {
				for _, e := range f.edges {
					s.Boundary[e.id] = p.end
				}
			}
			continue
		}
		// Placing all left nodes on the sink side bounds the cut.
		inf := c.plus(1, c.times(capacity, uint64(len(left))))
		if c.bad {
			return
		}
		g := mincut.New(2 + len(left) + len(right))
		base := 2 + len(left)
		for i, cost := range left {
			g.Add(0, 2+i, capacity)
			g.Add(2+i, 1, c.times(uint64(delta), cost))
		}
		if c.bad {
			return
		}
		for i := range right {
			g.Add(base+i, 1, capacity)
		}
		for _, e := range f.edges {
			u, v := e.u, e.v
			if up {
				u, v = v, u
			}
			g.Add(2+u, base+v, inf)
		}
		label := g.Cut()
		s.Cuts++
		for _, e := range f.edges {
			in := label[2+e.u] == 0
			if up {
				in = label[2+e.v] != 0
			}
			if in {
				if s.Boundary[e.id] != p.start {
					panic("blockstar: non-nested stage cuts")
				}
				s.Boundary[e.id] = p.end
			}
		}
	}
}

// PlanStages solves each pattern's chain independently. dims[t] is
// the list of widths, including input and output, for pattern t. A
// stage is dense in the supplied factorization, never replaced by
// the cheaper of that factorization and its collapsed matrix here.
// This planner needs only dimensions. CompileStages checks coefficients.
func (g Grid) PlanStages(dims [][]int, o StageOptions) (StagePlan, error) {
	if err := g.check(); err != nil {
		return StagePlan{}, err
	}
	if len(dims) != len(g.Patterns)/(g.Height*g.Width) || o.Boundary != nil && len(o.Boundary) != len(g.Blocks) {
		return StagePlan{}, ErrShape
	}
	mul, add := uint64(o.Multiply), uint64(o.Add)
	if mul == 0 && add == 0 {
		mul, add = 1, 1
	}
	s := StagePlan{Boundary: make([]int, len(g.Blocks))}
	copy(s.Boundary, o.Boundary)
	c := checked{}
	graph := c.graphs(g, len(dims), mul, add)
	seen := map[int]bool{}
	for k, d := range dims {
		if len(d) < 2 || d[0] != g.Width || d[len(d)-1] != g.Height {
			return StagePlan{}, ErrShape
		}
		for j := 1; j < len(d); j++ {
			if d[j] < 1 || d[j] > math.MaxInt/d[j-1] {
				return StagePlan{}, ErrShape
			}
		}
		f := graph[k]
		if len(f.edges) == 0 {
			continue
		}
		if o.Boundary == nil {
			c.solve(&s, f, d, mul, add)
		}
		if c.bad {
			return StagePlan{}, ErrCost
		}
		a := make([]int, len(f.cols))
		b := make([]int, len(f.rows))
		for i := range b {
			b[i] = len(d)
		}
		sum := uint64(0)
		for _, e := range f.edges {
			x := g.Blocks[e.id]
			j := s.Boundary[e.id]
			if j < 0 || j >= len(d) {
				return StagePlan{}, ErrShape
			}
			a[e.u] = max(a[e.u], j)
			b[e.v] = min(b[e.v], j)
			sum = c.plus(sum, uint64(d[j]))
			if mag(x.Scale) != 1 {
				s.Multiplies = c.plus(s.Multiplies, uint64(d[j]))
			}
		}
		if c.bad {
			return StagePlan{}, ErrCost
		}
		for _, j := range b {
			sum -= uint64(d[j])
		}
		for _, e := range f.edges {
			seen[g.Blocks[e.id].Row] = true
		}
		s.Additions = c.plus(s.Additions, sum)
		m := make([]uint64, len(d))
		z := make([]uint64, len(d))
		for j := 1; j < len(d); j++ {
			m[j] = c.plus(m[j-1], uint64(d[j]*d[j-1]))
			z[j] = c.plus(z[j-1], uint64(d[j]*(d[j-1]-1)))
		}
		if c.bad {
			return StagePlan{}, ErrCost
		}
		for _, j := range a {
			s.Multiplies = c.plus(s.Multiplies, m[j])
			s.Additions = c.plus(s.Additions, z[j])
		}
		for _, j := range b {
			s.Multiplies = c.plus(s.Multiplies, m[len(d)-1]-m[j])
			s.Additions = c.plus(s.Additions, z[len(d)-1]-z[j])
		}
	}
	total := -len(seen)
	for _, f := range graph {
		total += len(f.rows)
	}
	s.Additions = c.plus(s.Additions, c.times(uint64(total), uint64(g.Height)))
	s.Cost = c.plus(c.times(s.Multiplies, mul), c.times(s.Additions, add))
	if c.bad {
		return StagePlan{}, ErrCost
	}
	return s, nil
}
