package factorgrid

type twoSideValue struct {
	base  int64
	patch int
}

// A positive left index denotes a branch with two nonempty children.
// A negative left index encodes a cut node (-i-1), and right selects
// one of its right-hand column buckets. Patch references are one-based.
type twoSidePatch struct {
	left, right int
	delta       int64
}

type twoSidePatches []twoSidePatch

func (p *twoSidePatches) join(x, y int) int {
	if x == 0 {
		return y
	}
	if y == 0 {
		return x
	}
	*p = append(*p, twoSidePatch{left: x, right: y})
	return len(*p)
}

func (v *twoSideEval) cutValues(i int, patches *twoSidePatches) {
	t := &v.t[i]
	for k, x := range t.mode {
		t.base[k].base = x
	}
	if t.z == 0 {
		return
	}
	q := len(t.in.rep)
	t.head, t.link = make([]int, q), make([]int, v.width)
	for j, b := range t.in.id {
		t.link[j], t.head[b] = t.head[b], j+1
	}
	for k, mode := range t.mode {
		row := t.data[k*q : (k+1)*q]
		order := twoSideOrder(row)
		var delta int64
		for h, b := range order {
			value := row[b]
			if value == mode {
				continue
			}
			if h == 0 || value != row[order[h-1]] {
				delta = value - mode
			}
			*patches = append(*patches, twoSidePatch{left: -i - 1, right: b, delta: delta})
			t.base[k].patch = patches.join(t.base[k].patch, len(*patches))
		}
	}
}

func (v *twoSideEval) write(y []int64) {
	top := &v.t[0]
	if top.cut {
		v.stats.Cuts = 1
		q := len(top.in.rep)
		for i, a := range v.p.roots {
			row := top.data[a*q : (a+1)*q]
			for j, b := range top.in.id {
				y[i*v.width+j] = row[b]
			}
		}
		return
	}

	// Only the part above the selected cut needs a base circuit.
	top.active = true
	kept := uint64(0)
	for i, n := range v.p.nodes {
		t := &v.t[i]
		if !t.active {
			continue
		}
		if t.cut {
			v.stats.Cuts++
			v.stats.Differences += t.e
			v.stats.Corrections += t.z
			kept += t.spent
		} else {
			v.stats.BaseAdds += uint64(len(n.rows))
			v.t[n.l].active, v.t[n.r].active = true, true
		}
	}
	v.stats.DiscardedAdds = top.spent - kept

	var patches twoSidePatches
	for i := len(v.t) - 1; i >= 0; i-- {
		n, t := &v.p.nodes[i], &v.t[i]
		if !t.active {
			continue
		}
		t.base = make([]twoSideValue, len(n.rows))
		if t.cut {
			v.cutValues(i, &patches)
			continue
		}
		l, r := v.t[n.l].base, v.t[n.r].base
		for k, a := range n.rows {
			x, z := l[a.x], r[a.y]
			t.base[k] = twoSideValue{x.base + z.base, patches.join(x.patch, z.patch)}
		}
	}

	// Unfold only branching paths to nonempty correction buckets.
	// Repeated output rows can point to the same patch tree.
	var stack []int
	for i, a := range v.p.roots {
		row := y[i*v.width : (i+1)*v.width]
		x := top.base[a]
		for j := range row {
			row[j] = x.base
		}
		if x.patch == 0 {
			continue
		}
		stack = append(stack, x.patch)
		for len(stack) > 0 {
			u := patches[stack[len(stack)-1]-1]
			stack = stack[:len(stack)-1]
			if u.left > 0 {
				stack = append(stack, u.left, u.right)
				continue
			}
			t := &v.t[-u.left-1]
			for h := t.head[u.right]; h != 0; h = t.link[h-1] {
				row[h-1] += u.delta
			}
		}
	}
}
