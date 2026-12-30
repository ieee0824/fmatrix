package orbit

// In the reduced problem each row and column has an unknown sign
// on its incoming edge. A forbidden sign pair gives a 2-CNF clause.
// Generating all edges implicitly avoids quadratic extra memory.
type twinSystem struct {
	a          []int64
	n          int
	rows, cols []int
	up, left   []int
	match      []int
}

func twinMakeSystem(a []int64, n int, r, c *twinAxis) twinSystem {
	h := len(r.rep)
	u := twinSystem{a, n, make([]int, h), c.rep, make([]int, h), make([]int, h), r.match}
	for i, v := range r.rep {
		u.rows[i] = v * n
		u.up[i] = -1
		if p := r.parent[i]; p >= 0 {
			u.up[i] = r.rep[p] * n
		}
	}
	for j, p := range c.parent {
		u.left[j] = -1
		if p >= 0 {
			u.left[j] = c.rep[p]
		}
	}
	return u
}

// Evaluate in the input ring. In particular no absolute value or
// division is used for an edge containing the most negative word.
func (u *twinSystem) entry(i, j int, rowNeg, colNeg bool) int64 {
	a, b, p, q := u.rows[i], u.cols[j], u.up[i], u.left[j]
	x := u.a[a+b]
	if q >= 0 {
		if colNeg {
			x += u.a[a+q]
		} else {
			x -= u.a[a+q]
		}
	}
	if p >= 0 {
		y := u.a[p+b]
		if q >= 0 {
			if colNeg {
				y += u.a[p+q]
			} else {
				y -= u.a[p+q]
			}
		}
		if rowNeg {
			x += y
		} else {
			x -= y
		}
	}
	return x
}

func (u *twinSystem) check(neg []bool) bool {
	h := len(u.rows)
	for i := range h {
		for j := range h {
			if (u.entry(i, j, neg[i], neg[h+j]) != 0) != (u.match[i] == j) {
				return false
			}
		}
	}
	return true
}

func (u *twinSystem) forbidden(v, w int) bool {
	half := 2 * len(u.rows)
	if v >= half {
		v, w = w, v
	}
	i, j := v/2, (w-half)/2
	return (u.entry(i, j, v&1 != 0, w&1 != 0) != 0) != (u.match[i] == j)
}

func (u *twinSystem) solve() ([]bool, bool) {
	h := len(u.rows)
	neg := make([]bool, 2*h)
	if u.check(neg) {
		return neg, true
	}
	neg, ok := twinChoices(2*h, true, u.forbidden)
	return neg, ok && u.check(neg)
}

// A literal is 2*variable+bit. A forbidden pair (v,!w) induces
// v -> w and !w -> !v. In the reversed graph test (!v,w).
// Kosaraju's two DFS passes scan neighbors only when needed. In
// bipartite mode a variable interacts only with the opposite half.
func twinChoices(size int, bipartite bool, bad func(int, int) bool) ([]bool, bool) {
	neg := make([]bool, size)
	span := 2 * size
	if bipartite {
		span = size
	}
	type frame struct{ v, next int }
	stack := make([]frame, 0, 2*size)
	post := make([]int, 0, 2*size)
	comp := make([]int, 2*size)
	visit := func(start, id int, reverse bool) {
		comp[start] = id
		stack = append(stack, frame{start, 0})
		for len(stack) > 0 {
			at := len(stack) - 1
			f := stack[at]
			if f.next == span {
				if !reverse {
					post = append(post, f.v)
				}
				stack = stack[:at]
				continue
			}
			stack[at].next++
			w := f.next
			if bipartite && f.v < span {
				w += span
			}
			if comp[w] != 0 {
				continue
			}
			x, y := f.v, w
			if reverse {
				x ^= 1
			} else {
				y ^= 1
			}
			if !bad(x, y) {
				continue
			}
			comp[w] = id
			stack = append(stack, frame{w, 0})
		}
	}
	for v := range comp {
		if comp[v] == 0 {
			visit(v, 1, false)
		}
	}
	clear(comp)
	id := 0
	for i := len(post) - 1; i >= 0; i-- {
		if v := post[i]; comp[v] == 0 {
			id++
			visit(v, id, true)
		}
	}
	for i := range neg {
		yes, no := comp[2*i+1], comp[2*i]
		if yes == no {
			return nil, false
		}
		neg[i] = yes > no
	}
	return neg, true
}

// RecognizeTwin recognizes signed and independently permuted
// products of two tree path matrices with a weighted matching in
// between. Whole signed duplicates and zero rows or columns are
// allowed. A type of depth d must exhibit d distinct nonzero
// magnitudes. If ok is true the returned plan is optimal in the
// two-tree Arithmetic model. A false result does not preclude a
// cheap plan in this or another model.
//
// Time O(m*n), auxiliary space O(m+n) for fixed-width words.
func RecognizeTwin(a []int64, m, n int) (plan *TwinPlan, ok bool, err error) {
	if !valid(m, n) || len(a) != m*n {
		return nil, false, ErrShape
	}
	w, r, c := twinAxes(a, m, n)
	h := len(r.rep)
	if h != len(c.rep) {
		return nil, false, nil
	}
	p := &TwinPlan{m: m, n: n, bound: r.bound + c.bound}
	if h == 0 {
		return p, true, nil
	}
	if !w.partners(a, &r, &c, n) || !w.parents(a, &r, &c, n, 1) || !w.parents(a, &c, &r, 1, n) {
		return nil, false, nil
	}
	system := twinMakeSystem(a, n, &r, &c)
	neg, ok := system.solve()
	if !ok {
		return nil, false, nil
	}
	return twinAssemble(&r, &c, neg, &system, p), true, nil
}

func twinAssemble(r, c *twinAxis, neg []bool, system *twinSystem, p *TwinPlan) *TwinPlan {
	h := len(r.rep)
	p.row = r.steps(neg[:h], false)
	p.col = c.steps(neg[h:], true)
	p.terms = make([]twinTerm, h)
	for i, j := range r.match {
		x := system.entry(i, j, neg[i], neg[h+j])
		p.terms[i] = twinTerm{int32(r.rep[i]), int32(c.rep[j]), x}
	}
	return p
}
