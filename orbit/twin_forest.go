package orbit

import "slices"

// RecognizeTwinForest tests attainment of the connectivity bound
// when the counts of nonzero types up to a sign agree on both
// sides. If these counts differ it returns no plan. Neither a
// matching nor an order is required as input.
//
// This class permits repeated nonzero magnitudes on a path. It
// includes examples outside the scope of RecognizeTwin and vice
// versa. Time O(m*n), additional space O(m+n).
func RecognizeTwinForest(a []int64, m, n int) (*TwinPlan, bool, error) {
	if !valid(m, n) || len(a) != m*n {
		return nil, false, ErrShape
	}
	_, r, c := twinAxes(a, m, n)
	h := len(r.rep)
	if h != len(c.rep) {
		return nil, false, nil
	}
	p := &TwinPlan{m: m, n: n, bound: twinConnected(a, n, &r, &c)}
	if h == 0 {
		return p, true, nil
	}
	f := twinForest{a: a, n: n, r: &r, c: &c}
	if !f.match() {
		return nil, false, nil
	}
	want := p.bound - 2*h - len(r.copies) - len(c.copies)
	if want < 0 || !f.skeleton(want) {
		return nil, false, nil
	}
	color, ok := twinChoices(len(f.edges), false, f.bad)
	if !ok {
		return nil, false, nil
	}
	neg := f.orient(color)
	system := twinMakeSystem(a, n, &r, &c)
	if !system.check(neg) {
		return nil, false, nil
	}
	return twinAssemble(&r, &c, neg, &system, p), true, nil
}

type twinArc struct {
	i, j     int
	row, col int64
}

type twinForest struct {
	a     []int64
	n     int
	r, c  *twinAxis
	order []int
	edges []twinArc
}

func (f *twinForest) val(i, j int) int64 {
	return f.a[f.r.rep[i]*f.n+f.c.rep[f.r.match[j]]]
}

// Removing the row of a sink exposes another sink. If no active
// row has degree one there cannot be a unique perfect matching.
func (f *twinForest) match() bool {
	r, c := f.r, f.c
	h := len(r.rep)
	r.match = make([]int, h)
	c.match = make([]int, h)
	degree := make([]int, h)
	var stack []int
	for j := range h {
		c.match[j] = -1
	}
	for i, x := range r.rep {
		r.match[i] = -1
		for _, y := range c.rep {
			if f.a[x*f.n+y] != 0 {
				degree[i]++
			}
		}
		if degree[i] == 1 {
			stack = append(stack, i)
		}
	}
	for len(stack) > 0 {
		i := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if degree[i] != 1 {
			return false
		}
		v := -1
		for j, y := range c.rep {
			if c.match[j] < 0 && f.a[r.rep[i]*f.n+y] != 0 {
				v = j
				break
			}
		}
		if v < 0 {
			return false
		}
		r.match[i], c.match[v] = v, i
		f.order = append(f.order, i)
		for k, x := range r.rep {
			if r.match[k] < 0 && f.a[x*f.n+c.rep[v]] != 0 {
				degree[k]--
				if degree[k] == 1 {
					stack = append(stack, k)
				}
			}
		}
	}
	slices.Reverse(f.order)
	return len(f.order) == h
}

// A row step i <- j must copy all of j's nonzeros with one
// common sign. The transposed test is the column step i -> j.
func (f *twinForest) coefficient(i, j int, row bool) int64 {
	plus, minus := true, true
	for k := range f.order {
		var x, y int64
		if row {
			x, y = f.val(i, k), f.val(j, k)
		} else {
			x, y = f.val(k, j), f.val(k, i)
		}
		if y == 0 {
			continue
		}
		plus = plus && x == y
		minus = minus && x == -y
		if !plus && !minus {
			return 0
		}
	}
	if plus {
		return 1
	}
	return -1
}

// On a directed forest, a nonzero covers its entire directed
// subpath. Charge one scan only for each retained arc. At most
// h-components scans are permitted, even on malformed inputs.
func (f *twinForest) skeleton(want int) bool {
	marked := make([]int, len(f.order))
	for pos, i := range f.order {
		for _, j := range f.order[pos+1:] {
			if marked[j] == pos+1 || f.val(i, j) == 0 {
				continue
			}
			if len(f.edges) >= want {
				return false
			}
			r, c := f.coefficient(i, j, true), f.coefficient(i, j, false)
			if r == 0 && c == 0 {
				return false
			}
			f.edges = append(f.edges, twinArc{i, j, r, c})
			for k := range f.order {
				if f.val(j, k) != 0 {
					marked[k] = pos + 1
				}
			}
		}
	}
	// Every omitted edge lies within a connected component of
	// the retained graph or the final mixed-difference check fails.
	return len(f.edges) == want
}

// Color 0 selects a row step and color 1 a column step. The
// underlying forest is directed in the direction of propagation
// from an output row towards an input column. A valid nonzero
// path consists of row arcs followed by column arcs.
func (f *twinForest) bad(x, y int) bool {
	a, b := f.edges[x/2], f.edges[y/2]
	ac, bc := x&1 != 0, y&1 != 0
	if x/2 == y/2 {
		return x == y && (ac && a.col == 0 || !ac && a.row == 0)
	}
	if ac == bc {
		if ac {
			return a.j == b.j
		}
		return a.i == b.i
	}
	if !ac {
		a, b = b, a
	}
	return a.j == b.i && f.val(a.i, b.j) != 0
}

func (f *twinForest) orient(color []bool) []bool {
	r, c := f.r, f.c
	h := len(f.order)
	neg := make([]bool, 2*h)
	r.parent = make([]int, h)
	c.parent = make([]int, h)
	for k := range h {
		r.parent[k], c.parent[k] = -1, -1
	}
	for k, e := range f.edges {
		if color[k] {
			j := r.match[e.j]
			c.parent[j] = r.match[e.i]
			neg[h+j] = e.col < 0
		} else {
			r.parent[e.i] = e.j
			neg[e.i] = e.row < 0
		}
	}
	for k, i := range f.order {
		j := r.match[i]
		c.depth[j] = 1
		if p := c.parent[j]; p >= 0 {
			c.depth[j] += c.depth[p]
		}
		u := f.order[h-1-k]
		r.depth[u] = 1
		if p := r.parent[u]; p >= 0 {
			r.depth[u] += r.depth[p]
		}
	}
	return neg
}
