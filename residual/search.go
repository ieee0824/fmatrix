package residual

// Search configures the joint optimization. Each residual product costs
// one unit. Optional costs apply per stored nonzero and per scalar restore
// addition. Sweeps bounds alternating improvements from each start.
// ExactLimit caps a finite weight search (zero disables it). If no
// such enumeration fits, it also caps the number of oriented edge
// pairs for a separate proof of independent optimality.
//
// Full graphs take quadratic edge space and O(k) bits per edge. For large
// inputs use bounded radii or Prepare's linear predecessor path.
type Search struct {
	Rows, Cols                        Graph
	Sweeps, ExactLimit                int
	ValueCost, RowAddCost, ColAddCost uint16
}

// Certificate is relative to the exact edges admitted by Search. Score
// equals Products for zero penalties. Independent minimizes the number
// of nonzeros on each side separately (reported in Score units).
type Certificate struct {
	Independent, LowerBound, Score int64
	LeftEdges, RightEdges          int
	WeightsTried                   int
	// OrderClasses is nonzero if exact search used orders of projected
	// subset sums instead of enumerating individual count vectors.
	OrderClasses int
	Optimal      bool
}

func dot(x, y []int64) int64 {
	var v int64
	for i, a := range x {
		v += a * y[i]
	}
	return v
}

type problem struct {
	a, b            graph
	value, row, col int64
}

func (p *problem) left(w []int64) choice  { return p.a.minimum(w, p.value, p.row) }
func (p *problem) right(w []int64) choice { return p.b.minimum(w, p.value, p.col) }

func (p *problem) cost(x choice, link int64) int64 {
	total := x.links * link
	if p.value != 0 {
		for _, v := range x.count {
			total += v * p.value
		}
	}
	return total
}
func (p *problem) score(x, y choice) int64 {
	return dot(x.count, y.count) + p.cost(x, p.row) + p.cost(y, p.col)
}

// A box covers all possible per-coordinate nonzero counts on one side.
// A zero lower bound means the entire original coordinate is identically
// zero, so its upper bound is also zero.
type box struct {
	low, high []int64
	count     int
	rep       []int
	dim       int
}

func sizeBox(low, high []int64, limit int) box {
	count := 1
	for i, v := range low {
		width := int(high[i] - v + 1)
		if count > limit/width {
			return box{}
		}
		count *= width
	}
	return box{low: low, high: high, count: count}
}

func (g *graph) box(limit int) box {
	return sizeBox(g.lower, g.upper, limit)
}

func smaller(x, y box) bool { return x.count > 0 && (y.count == 0 || x.count < y.count) }

func (p *problem) weights(limit int) (box, bool) {
	// The first side to optimize is the opposite side of the count box.
	b := p.b.box(limit)
	flip := false
	if x := p.a.box(limit); smaller(x, b) {
		b, flip = x, true
	}
	if p.row == 0 && p.col == 0 && p.value == 0 {
		// Pure product count only. Never intersect order representatives
		// with count bounds: these are separate sufficient searches.
		for j, g := range [2]*graph{&p.a, &p.b} {
			other := [2]*graph{&p.b, &p.a}[j]
			rep := g.classes(other)
			count := orderCount[len(rep)]
			if len(rep) > 0 && count <= limit && (b.count == 0 || count < b.count) {
				b, flip = box{count: count, rep: rep, dim: g.d}, j == 1
			}
		}
	}
	return b, flip
}

func (b box) visit(f func([]int64) bool) {
	if b.count == 0 {
		return
	}
	if len(b.rep) > 0 {
		b.visitOrders(f)
		return
	}
	w := append([]int64(nil), b.low...)
	for range b.count {
		if f(w) {
			return
		}
		for i := range w {
			if w[i] < b.high[i] {
				w[i]++
				break
			}
			w[i] = b.low[i]
		}
	}
}

func (p *problem) solve(s Search) (forest, forest, Certificate) {
	ones := make([]int64, p.a.d)
	for i := range ones {
		ones[i] = 1
	}
	x0, y0 := p.a.minimum(ones, 0, 0), p.b.minimum(ones, 0, 0)
	x1, y1 := p.left(p.b.lower), p.right(p.a.lower)
	lower := dot(x1.count, p.b.lower) + p.cost(x1, p.row) + dot(p.a.lower, y1.count) + p.cost(y1, p.col) - dot(p.a.lower, p.b.lower)
	bestX, bestY := x0, y0
	c := Certificate{Independent: p.score(x0, y0), LowerBound: lower, Score: p.score(x0, y0), LeftEdges: len(p.a.edges), RightEdges: len(p.b.edges)}
	update := func(x, y choice) bool {
		if score := p.score(x, y); score < c.Score {
			bestX, bestY, c.Score = x, y, score
		}
		return c.Score == c.LowerBound
	}
	update(x1, y1)
	for _, start := range [][2]choice{{x0, y0}, {x1, y1}} {
		for _, flip := range []bool{false, true} {
			x, y := start[0], start[1]
			for step := 0; step < s.Sweeps && c.Score > lower; step++ {
				prev := p.score(x, y)
				if flip {
					y = p.right(x.count)
					x = p.left(y.count)
				} else {
					x = p.left(y.count)
					y = p.right(x.count)
				}
				if update(x, y) || p.score(x, y) == prev {
					break
				}
			}
		}
	}
	if c.Score > lower && s.ExactLimit > 0 {
		b, flip := p.weights(s.ExactLimit)
		c.OrderClasses = len(b.rep)
		b.visit(func(w []int64) bool {
			c.WeightsTried++
			if flip {
				y := p.right(w)
				return update(p.left(y.count), y)
			}
			x := p.left(w)
			return update(x, p.right(x.count))
		})
		c.Optimal = b.count > 0 && c.WeightsTried == b.count
		if b.count == 0 {
			if x, y, ok := p.separated(s.ExactLimit); ok {
				update(x, y)
				c.LowerBound = c.Score
			}
		}
	}
	c.Optimal = c.Optimal || c.Score == c.LowerBound
	return bestX.forest, bestY.forest, c
}

// Optimize chooses the two forests, then discards the graphs. A result
// that is not certified is still a valid plan; Score-LowerBound bounds
// the possible improvement in the stated objective, not in elapsed time.
func Optimize(a, b []float32, m, k, n int, s Search) (*Plan, Certificate, error) {
	if s.Rows.Span < 0 || s.Rows.Radius < 0 || s.Cols.Span < 0 || s.Cols.Radius < 0 || s.Sweeps < 0 || s.ExactLimit < 0 {
		return nil, Certificate{}, ErrOptions
	}
	if err := validate(a, b, m, k, n); err != nil {
		return nil, Certificate{}, err
	}
	p := problem{
		a: makeGraph(a, m, k, false, s.Rows), b: makeGraph(b, n, k, true, s.Cols),
		value: int64(s.ValueCost), row: int64(s.RowAddCost) * int64(n), col: int64(s.ColAddCost) * int64(m),
	}
	rows, cols, cert := p.solve(s)
	return encode(a, b, m, k, n, rows, cols), cert, nil
}
