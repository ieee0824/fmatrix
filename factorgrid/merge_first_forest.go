package factorgrid

// firstForest expands each shared sum at its earliest output and
// treats every later direct occurrence as a leaf. It stores the
// expression in postorder of definition, not execution order.
type firstList struct {
	lo, hi            int
	first, last, when int
	leaves, delta     int
}
type firstChild struct {
	index int
	kind  byte
}
type firstForest struct {
	named, products int
	rows            []firstList
	children        []firstChild
}

func firstOrder(a *tapeGraph) firstForest {
	for i := range a.gates {
		a.gates[i].keep = a.gates[i].uses > 1
	}
	t := a.encode(false, 0)
	products := len(a.products)
	h := len(t.lengths) - len(a.roots)
	f := firstForest{h, products, make([]firstList, products+len(t.lengths)), make([]firstChild, len(t.refs))}
	pos := 0
	for i, n := range t.lengths {
		f.rows[products+i].lo = pos
		pos += int(n)
		f.rows[products+i].hi = pos
	}
	// Different uses have disjoint sets of reachable outputs. An atom
	// would otherwise occur twice in the same row. Thus the first and
	// final consumers are unambiguous even if their terms are reordered.
	for i := len(f.rows) - 1; i >= products; i-- {
		v := &f.rows[i]
		if i >= products+h {
			v.when = i - products - h + 1
		}
		if v.when == 0 {
			panic("unreachable shared sum")
		}
		for j := v.lo; j < v.hi; j++ {
			x := int(t.refs[j]) - 1 - a.inputs
			if x < 0 {
				continue
			}
			u := &f.rows[x]
			if u.when == 0 || v.when < u.when {
				u.first = j
				u.when = v.when
			}
			if u.last == 0 || v.when > f.rows[u.last-1].when {
				u.last = i + 1
			}
		}
	}
	for i := range f.rows {
		v := &f.rows[i]
		if i < products {
			// A product is evaluated at its first direct use. A repeated
			// product is saved by the multiply action itself.
			v.leaves = 1
			if f.rows[v.last-1].when != v.when {
				v.delta = 1
			}
			continue
		}
		for j := v.lo; j < v.hi; j++ {
			x := int(t.refs[j]) - 1
			c := firstChild{x, firstAtom}
			weight, change := 1, 0
			if x >= a.inputs {
				c.index = x - a.inputs
				u := &f.rows[c.index]
				switch {
				case j == u.first:
					c.kind = firstSave
					if c.index < products {
						c.kind = firstScale
					}
					weight, change = u.leaves, u.delta
				case i+1 == u.last:
					c.kind = firstLast
					change = -1
				default:
					c.kind = firstRead
				}
			}
			f.children[j] = c
			v.leaves += weight
			v.delta += change
		}
		if i < products+h {
			v.delta++
		}
		f.order(f.children[v.lo:v.hi])
	}
	return f
}

// Execute children with negative change in the live set first.
// With fused additions no other sorting is needed: the pending
// partial sums always fit in space not in use by saved results.
func (f firstForest) order(a []firstChild) {
	cut := 0
	for i, v := range a {
		if v.kind == firstLast || v.kind == firstSave && f.rows[v.index].delta < 0 {
			a[i], a[cut] = a[cut], a[i]
			cut++
		}
	}

}

type firstFrame struct{ i, j int }

// The final action of each child is an atom, a later use, or a
// save. Fuse its addition into that action for every noninitial child.
func (f firstForest) walk(emit func(op byte, index int)) {
	var stack []firstFrame
	for i := f.products + f.named; i < len(f.rows); i++ {
		out := f.rows[i]
		if out.lo == out.hi {
			emit(firstZero, 0)
			continue
		}
		stack = append(stack, firstFrame{i, out.lo})
		for len(stack) > 0 {
			at := &stack[len(stack)-1]
			if at.j == f.rows[at.i].hi {
				v := at.i
				stack = stack[:len(stack)-1]
				if len(stack) == 0 {
					emit(firstOut, 0)
					continue
				}
				parent := stack[len(stack)-1]
				op := byte(firstSave)
				if parent.j-1 > f.rows[parent.i].lo {
					op |= firstAdd
				}
				emit(op, v)
				continue
			}
			c := f.children[at.j]
			op := c.kind
			if at.j > f.rows[at.i].lo {
				op |= firstAdd
			}
			at.j++
			if c.kind == firstSave {
				stack = append(stack, firstFrame{c.index, f.rows[c.index].lo})
			} else {
				emit(op, c.index)
			}
		}
	}
}
