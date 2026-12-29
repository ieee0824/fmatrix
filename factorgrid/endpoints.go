package factorgrid

// CompileEndpoints compares the row-first and column-first choices
// of exterior integer multipliers before allocating coefficient tables.
// For each it searches the same set of orders and transfers as CompileJoint.
// This does not exhaust all possible exterior multipliers.
func CompileEndpoints(a []int64, m, n int, goal Objective, extra int) (*Matrix, error) {
	return compilePlanned(a, m, n, goal, extra, bothEnds)
}

type planMode uint8

const (
	orderOnly planMode = iota
	jointMoves
	bothEnds
)

func stripColumns(v view, l Layout) (*Matrix, core) {
	r := Layout{Height: l.Width, Width: l.Height, Axes: l.Axes, Row: l.Col, Col: l.Row}
	p, d := strip(v.transpose(), r)
	p.h, p.w = p.w, p.h
	p.rows, p.cols = p.cols, p.rows
	return p, core{v, d.col, d.row, d.in, d.out}
}

// If row scales differ only by a common ratio, column primitivity
// forces equality of every core entry. The converse holds as well.
func sameNormalization(d, e core) bool {
	z := fraction{d.out[0], e.out[0]}
	for i, x := range d.out {
		if (fraction{x, e.out[i]}).cmp(z) != 0 {
			return false
		}
	}
	return true
}

type route struct {
	order, path []int
	c           *crossing
	cost        price
}

// Non-binary search already evaluates the objective. For the binary
// shortcut we only need the bill when comparing different cores.
func selectRoute(d core, l Layout, goal Objective, limit int, mode planMode, bill bool) route {
	var z route
	if mode != orderOnly && movableOrder(l.Axes) {
		z.order, z.path, z.c, z.cost = jointOrder(d, l, goal, limit)
		return z
	}
	order, ok := binaryOrder(d, l)
	if !ok {
		z.order, z.cost = choose(d, l, goal, limit)
		return z
	}
	z.order = order
	if bill {
		n, k := l.Width, len(l.Axes)
		w := newPlanner(d, l, n)
		mask := 0
		for j := range k {
			i := j
			if order != nil {
				i = order[j]
			}
			w.state(mask)
			u := w.catalog.classify(w.old, 2, n>>(i+1))
			_, b := layoutCost(4, n/2, u)
			z.cost.bytes += b
			z.cost.ops += 3 * n
			mask |= 1 << i
		}
	}
	return z
}
