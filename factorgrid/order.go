package factorgrid

import "errors"

type Objective uint8

const (
	// OperationsFirst minimizes adds plus multiplies, breaking ties
	// by actual table and index bytes.
	OperationsFirst Objective = iota
	// StorageFirst minimizes table and index bytes, breaking ties
	// by adds plus multiplies.
	StorageFirst
)

var ErrObjective = errors.New("factorgrid: invalid objective")

// CompilePlanned selects a permutation of the finest scaled axes.
// It considers all orders whose live vector never exceeds the larger
// endpoint. Each stage stores equal tables once if doing so pays for
// its indices. Time O(m*n+k*p*q), auxiliary space O(m+n), with k
// axes and a p by q primitive core on fixed-size integer inputs.
func CompilePlanned(a []int64, m, n int, goal Objective) (*Matrix, error) {
	return CompileExtra(a, m, n, goal, 0)
}

var ErrExtra = errors.New("factorgrid: negative extra capacity")

// CompileExtra allows up to extra additional live int64 elements beyond
// max(core height,core width). WorkLen includes the separate short
// scratch vector. The objective still charges stage payload only for
// storage. Extra need not be small, but planning can take up to
// O(m+n+min(max(p,q)+extra,product(max(row_i,col_i)))) scratch words.
// Time is O(m*n + k*p*q) for every capacity.
func CompileExtra(a []int64, m, n int, goal Objective, extra int) (*Matrix, error) {
	return compilePlanned(a, m, n, goal, extra, false)
}

func compilePlanned(a []int64, m, n int, goal Objective, extra int, joint bool) (*Matrix, error) {
	if extra < 0 {
		return nil, ErrExtra
	}
	if goal != OperationsFirst && goal != StorageFirst {
		return nil, ErrObjective
	}
	v, err := source(a, m, n)
	if err != nil {
		return nil, err
	}
	col, row := v.coordinates(), v.transpose().coordinates()
	l := v.connect(row, col)
	p, d := strip(v, l)
	if len(l.Axes) > 1 {
		bound := 1
		for _, g := range l.Axes {
			bound *= max(g.Rows, g.Cols)
		}
		end := max(l.Height, l.Width)
		limit := end + min(extra, bound-end)
		if joint && movableOrder(l.Axes) {
			order, path, c := jointOrder(d, l, goal, limit)
			l = permute(l, order)
			remap(p.rows, d.row, l.Row)
			remap(p.cols, d.col, l.Col)
			p.rebuild(c, d, l, path)
			return p, nil
		}
		order, ok := binaryOrder(d, l)
		if !ok {
			order, _ = choose(d, l, goal, limit)
		}
		if order != nil {
			l = permute(l, order)
			// The physical scales are independent of the order. Only
			// the word numbers and the choice of representatives move.
			remap(p.rows, d.row, l.Row)
			remap(p.cols, d.col, l.Col)
		}
	}
	p.build(d, l.Axes, true)
	return p, nil
}

func remap(positions []place, rep, labels []int) {
	for i, z := range labels {
		if positions[i].word < 0 {
			positions[i].word = ^z
		} else {
			positions[i].word = z
			rep[z] = i
		}
	}
}
func permute(l Layout, order []int) Layout {
	k := len(order)
	dest := make([]int, k)
	axes := make([]Axis, k)
	for i, j := range order {
		dest[j] = i
		axes[i] = l.Axes[j]
	}
	return Layout{l.Height, l.Width, axes, regroup(l.Row, l.Axes, dest, k, true), regroup(l.Col, l.Axes, dest, k, false)}
}

type price struct {
	ops   int
	bytes uint64
	last  int
}

func (x price) before(y price, goal Objective) bool {
	if y.last < 0 {
		return true
	}
	if goal == StorageFirst {
		return x.bytes < y.bytes || x.bytes == y.bytes && x.ops < y.ops
	}
	return x.ops < y.ops || x.ops == y.ops && x.bytes < y.bytes
}

// The state of a subset is its GCD table with digits in their
// original positions. Active digits index outputs, others inputs.
// Recompute it in the default order (all contractions first) instead
// of retaining an array of vectors, one per subset.
type planner struct {
	d         core
	l         Layout
	base      []uint64
	old, buf  []uint64
	row, next []int
	rs, cs    []int
	catalog   catalog
}

func newPlanner(d core, l Layout, n int) *planner {
	w := frontierSpace(d, l, n)
	w.catalog = newCatalog(n)
	return w
}

func frontierSpace(d core, l Layout, n int) *planner {
	k := len(l.Axes)
	w := &planner{d: d, l: l, base: make([]uint64, l.Width),
		old: make([]uint64, n), buf: make([]uint64, n),
		row: make([]int, n), next: make([]int, n),
		rs: make([]int, k), cs: make([]int, k)}
	for j := range w.base {
		w.base[j] = d.at(0, j)
	}
	r, c := 1, 1
	for i := k - 1; i >= 0; i-- {
		w.rs[i], w.cs[i] = r, c
		r *= l.Axes[i].Rows
		c *= l.Axes[i].Cols
	}
	return w
}

func (w *planner) state(mask int) int { return w.frontier(mask, false) }

// Keep the original digit positions on both sides of a cut.
// A transposed sweep applies the selected axes in reverse order,
// so contractions still precede expansions.
func (w *planner) frontier(mask int, reverse bool) int {
	n := copy(w.old, w.base)
	clear(w.row[:n])
	tail := 1
	for j := range w.l.Axes {
		i := j
		if reverse {
			i = len(w.l.Axes) - 1 - j
		}
		g := w.l.Axes[i]
		if mask&(1<<i) == 0 {
			if reverse {
				tail *= g.Cols
			}
			continue
		}
		step := w.cs[i]
		if reverse {
			step = tail
			tail *= g.Rows
		}
		r, c := g.Rows, g.Cols
		for p := range n / (c * step) {
			for t := range step {
				start := p*c*step + t
				x := w.row[start]
				for h := range r {
					a := uint64(0)
					for j := range c {
						// The current frontier stride can differ from the
						// original input stride when moving right to left.
						v := w.d.change(x, h*w.rs[i], j*w.cs[i], w.old[start+j*step])
						a = gcd(a, v)
						if a == 1 {
							break
						}
					}
					q := (p*r+h)*step + t
					w.buf[q] = a
					w.next[q] = x + h*w.rs[i]
				}
			}
		}
		w.old, w.buf = w.buf, w.old
		w.row, w.next = w.next, w.row
		n = n / c * r
	}
	return n
}

func choose(d core, l Layout, goal Objective, capacity int) ([]int, price) {
	k := len(l.Axes)
	w := newPlanner(d, l, capacity)
	dp := make([]price, 1<<k)
	for i := range dp {
		dp[i].last = -1
	}
	full := len(dp) - 1
	for mask := range full {
		if mask != 0 && dp[mask].last < 0 {
			continue
		}
		n := w.state(mask)
		step := 1
		for i := k - 1; i >= 0; i-- {
			r, c := l.Axes[i].Rows, l.Axes[i].Cols
			bit := 1 << i
			if mask&bit != 0 {
				step *= r
				continue
			}
			groups := n / c
			if groups <= len(w.old)/r {
				u := w.catalog.classify(w.old[:n], c, step)
				_, bytes := layoutCost(r*c, groups, u)
				next := price{dp[mask].ops + groups*r*(2*c-1), dp[mask].bytes + bytes, i}
				if next.before(dp[mask|bit], goal) {
					dp[mask|bit] = next
				}
			}
			step *= c
		}
	}
	order := make([]int, k)
	mask := full
	for i := k - 1; i >= 0; i-- {
		j := dp[mask].last
		if j < 0 {
			panic("default order must be feasible")
		}
		order[i] = j
		mask &^= 1 << j
	}
	return order, dp[full]
}

// Step describes one executed stage. StoredTables can be larger
// than the number of distinct tables when indices would cost more.
type Step struct {
	Axis
	Contexts, StoredTables, IndexBytes int
}

func (p *Matrix) Steps() []Step {
	out := make([]Step, len(p.stages))
	for i, s := range p.stages {
		out[i] = Step{s.Axis, s.prefix * s.suffix, len(s.coeff) / (s.Rows * s.Cols), len(s.codes)}
	}
	return out
}
