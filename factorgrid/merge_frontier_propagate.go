package factorgrid

// head and next are one-based inverse lists from a child column to
// all parent input columns referencing it. A nil degree denotes the
// shared identity map in FrontierPhysical mode.
type frontierFan struct {
	head, next, degree []int
}

func (v *frontierEval) fan(t *frontierTable, rep []int) frontierFan {
	if v.opt.Columns == FrontierPhysical {
		return v.direct
	}
	f := frontierFan{head: make([]int, t.q), next: make([]int, len(rep)), degree: make([]int, t.q)}
	for j, physical := range rep {
		b := t.id[physical]
		f.next[j], f.head[b] = f.head[b], j+1
		f.degree[b]++
	}
	return f
}

// Prices per child row are computed only once, even if the parent
// uses that row many times. This tests the cap before expansion.
func (f frontierFan) prices(t *frontierTable) []uint64 {
	out := make([]uint64, len(t.offset)-1)
	for i := range out {
		if f.degree == nil {
			out[i] = uint64(len(t.row(i)))
			continue
		}
		for _, e := range t.row(i) {
			out[i] += uint64(f.degree[e.index])
		}
	}
	return out
}

func (v *frontierEval) propagate() (*frontierTable, error) {
	if v.opt.Columns == FrontierPhysical {
		v.identity = make([]int, v.width)
		v.direct = frontierFan{head: make([]int, v.width), next: make([]int, v.width)}
		for j := range v.identity {
			v.identity[j], v.direct.head[j] = j, j+1
		}
	}
	v.sums = make([]int64, v.width)
	v.touched = make([]int, 0, v.width)
	tables := make([]frontierTable, len(v.p.nodes))
	for i := len(tables) - 1; i >= 0; i-- {
		n, t := &v.p.nodes[i], &tables[i]
		rep := v.identity
		t.id = v.identity
		if v.opt.Columns != FrontierPhysical {
			g := twoSideClasses(v.width, func(j int) uint64 {
				if n.leaf >= 0 {
					return uint64(v.x[n.leaf*v.width+j])
				}
				return twoSidePair(tables[n.l].id[j], tables[n.r].id[j])
			})
			rep, t.id = g.rep, g.id
		}
		t.q = len(rep)
		t.offset = make([]int, len(n.rows)+1)
		if v.opt.Center {
			t.base = make([]int64, t.q)
		}
		v.stats.RightInputs += uint64(t.q)
		if n.leaf >= 0 {
			if err := v.leaf(n, t, rep); err != nil {
				return nil, err
			}
		} else {
			if err := v.join(n, t, rep, &tables[n.l], &tables[n.r]); err != nil {
				return nil, err
			}
			tables[n.l], tables[n.r] = frontierTable{}, frontierTable{}
		}
		if v.opt.Center {
			if err := v.center(t); err != nil {
				return nil, err
			}
		}
		if i != 0 && v.opt.Columns == FrontierValues && t.q > 1 {
			t.refine()
		}
		v.stats.RightOutputs += uint64(t.q)
		v.stats.Nonzeros += uint64(len(t.entries))
	}
	return &tables[0], nil
}

func (v *frontierEval) leaf(n *twoSideNode, t *frontierTable, rep []int) error {
	cells := uint64(len(n.rows)) * uint64(t.q)
	if cells > v.opt.MaxWork-v.stats.Work() {
		return ErrFrontierWork
	}
	v.stats.LeafCells += cells
	t.entries = make([]frontierEntry, 0, int(cells))
	x := v.x[n.leaf*v.width : (n.leaf+1)*v.width]
	for k, a := range n.rows {
		c := a.coefficient
		if v.opt.Shift != 0 {
			c -= v.opt.Shift
		}
		if c != 0 {
			if c != 1 {
				v.stats.Products += uint64(t.q)
				if v.stats.Operations() > v.opt.MaxOperations {
					return ErrFrontierOperations
				}
			}
			for j, h := range rep {
				z := x[h]
				if c != 1 {
					z *= c
				}
				if z != 0 {
					t.entries = append(t.entries, frontierEntry{j, z})
				}
			}
		}
		t.offset[k+1] = len(t.entries)
	}
	return nil
}

func (v *frontierEval) join(n *twoSideNode, t *frontierTable, rep []int, l, r *frontierTable) error {
	lf, rf := v.fan(l, rep), v.fan(r, rep)
	lc, rc := lf.prices(l), rf.prices(r)
	var transfers uint64
	for _, a := range n.rows {
		transfers += lc[a.x] + rc[a.y]
	}
	if transfers > v.opt.MaxWork-v.stats.Work() {
		return ErrFrontierWork
	}
	v.stats.Transfers += transfers
	if v.opt.Center {
		v.stats.CenterAdds += uint64(t.q)
		if v.stats.Operations() > v.opt.MaxOperations {
			return ErrFrontierOperations
		}
		for j, physical := range rep {
			t.base[j] = l.base[l.id[physical]] + r.base[r.id[physical]]
		}
	}
	capacity := min(transfers, uint64(len(n.rows))*uint64(t.q))
	t.entries = make([]frontierEntry, 0, int(capacity))
	remaining := v.opt.MaxOperations - v.stats.Operations()
	for k, a := range n.rows {
		// Each parent column receives at most one value per side.
		// Zero marks untouched slots before the right sweep. After
		// a cancellation the slot will not be read by a third term.
		touched := v.touched[:0]
		for _, e := range l.row(a.x) {
			for h := lf.head[e.index]; h != 0; h = lf.next[h-1] {
				j := h - 1
				touched = append(touched, j)
				v.sums[j] = e.value
			}
		}
		for _, e := range r.row(a.y) {
			for h := rf.head[e.index]; h != 0; h = rf.next[h-1] {
				j := h - 1
				if v.sums[j] == 0 {
					touched = append(touched, j)
					v.sums[j] = e.value
				} else {
					if remaining == 0 {
						return ErrFrontierOperations
					}
					remaining--
					v.stats.Meets++
					v.sums[j] += e.value
					if v.sums[j] == 0 {
						v.stats.Cancelled++
					}
				}
			}
		}
		for _, j := range touched {
			if z := v.sums[j]; z != 0 {
				t.entries = append(t.entries, frontierEntry{j, z})
				v.sums[j] = 0
			}
		}
		t.offset[k+1] = len(t.entries)
	}
	return nil
}

// All arithmetic and work checks precede the first write to y.
func (v *frontierEval) write(y []int64, width int, t *frontierTable, first, shift []int64) error {
	head, next := make([]int, t.q), make([]int, v.width)
	freq := make([]int, t.q)
	for j, b := range t.id {
		next[j], head[b] = head[b], j+1
		freq[b]++
	}
	if v.opt.Center {
		for i, a := range v.p.nodes[0].rows {
			var nonzero uint64
			for _, e := range t.row(i) {
				nonzero += uint64(freq[e.index])
			}
			v.stats.OutputAdds += nonzero * uint64(a.frequency)
		}
		if v.stats.Operations() > v.opt.MaxOperations {
			return ErrFrontierOperations
		}
	}
	for i, a := range v.p.roots {
		row := y[i*width : (i+1)*width]
		if first != nil {
			row[0] = first[a]
			row = row[1:]
		}
		if v.opt.Center {
			for j, b := range t.id {
				row[j] = t.base[b]
			}
		} else {
			clear(row)
		}
		for _, e := range t.row(a) {
			for h := head[e.index]; h != 0; h = next[h-1] {
				if v.opt.Center {
					row[h-1] += e.value
				} else {
					row[h-1] = e.value
				}
			}
		}
		if shift != nil {
			for j, z := range shift {
				row[j] += z
			}
		}
		if first != nil {
			for j := range row {
				row[j] += first[a]
			}
		}
	}
	return nil
}
