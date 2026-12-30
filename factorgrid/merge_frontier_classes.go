package factorgrid

// mode is the most frequent residual among the a left classes. Ties
// go to the value occurring first by left class ID, including implicit
// zero. This choice commutes with translation, even across wraparound.
// col is in increasing row order and contains only nonzero residuals.
func frontierMode(col []frontierEntry, a int) int64 {
	best := a - len(col)
	if best > len(col) {
		return 0
	}
	first := 0
	for _, e := range col {
		if e.index != first {
			break
		}
		first++
	}
	var mode int64
	order := linearOrder(len(col), func(i int) uint64 { return uint64(col[i].value) })
	for lo := 0; lo < len(order); {
		e := col[order[lo]]
		hi := lo + 1
		for hi < len(order) && col[order[hi]].value == e.value {
			hi++
		}
		// linearOrder is stable, so e is the first occurrence.
		if hi-lo > best || hi-lo == best && e.index < first {
			best, first, mode = hi-lo, e.index, e.value
		}
		lo = hi
	}
	return mode
}

// Re-center without expanding sparse columns. A nonzero mode implies
// at least half the column was explicit, so even scanning all its rows
// costs at most twice its old number of entries.
func (v *frontierEval) center(t *frontierTable) error {
	if len(t.entries) == 0 {
		return nil
	}
	a := len(t.offset) - 1
	at := make([]int, t.q+1)
	for _, e := range t.entries {
		at[e.index+1]++
	}
	for j := range t.q {
		at[j+1] += at[j]
	}
	cursor := append([]int(nil), at[:t.q]...)
	cols := make([]frontierEntry, len(t.entries))
	for i := range a {
		for _, e := range t.row(i) {
			cols[cursor[e.index]] = frontierEntry{i, e.value}
			cursor[e.index]++
		}
	}
	change := make([]int64, t.q)
	touched := v.touched[:0]
	for j := range t.q {
		shift := frontierMode(cols[at[j]:at[j+1]], a)
		if shift != 0 {
			touched = append(touched, j)
			change[j] = shift
		}
	}
	if len(touched) == 0 {
		return nil
	}
	v.stats.Recenters += uint64(a+1) * uint64(len(touched))
	if v.stats.Operations() > v.opt.MaxOperations {
		return ErrFrontierOperations
	}
	for _, j := range touched {
		t.base[j] += change[j]
	}
	out := make([]frontierEntry, 0, len(t.entries))
	for i := range a {
		row := t.row(i)
		t.offset[i] = len(out)
		for _, e := range row {
			if change[e.index] == 0 {
				out = append(out, e)
			} else {
				v.sums[e.index] = e.value
			}
		}
		for _, j := range touched {
			z := v.sums[j] - change[j]
			v.sums[j] = 0
			if z != 0 {
				out = append(out, frontierEntry{j, z})
			}
		}
	}
	t.offset[a] = len(out)
	t.entries = out
	return nil
}

// Partition sparse columns by the entire vector of computed results.
// A fresh ID is assigned to each (old ID, nonzero value) pair in a
// row. Missing entries keep their old ID, so no zero scan is needed.
func (t *frontierTable) refine() {
	id, next := make([]int, t.q), 1
	if t.base != nil {
		g := twoSideClasses(t.q, func(j int) uint64 { return uint64(t.base[j]) })
		id, next = g.id, len(g.rep)
		if next == t.q {
			return
		}
	}
	limit := next + len(t.entries)
	tag, assigned := make([]int, limit), make([]int, limit)
	stamp := 0
	for i := 0; i+1 < len(t.offset); i++ {
		row := t.row(i)
		if len(row) == 0 {
			continue
		}
		if len(row) == 1 {
			id[row[0].index] = next
			next++
			continue
		}
		order := linearOrder(len(row), func(k int) uint64 { return uint64(row[k].value) })
		var prev int64
		for pos, k := range order {
			e := row[k]
			if pos == 0 || e.value != prev {
				stamp++
				prev = e.value
			}
			old := id[e.index]
			if tag[old] != stamp {
				tag[old], assigned[old] = stamp, next
				next++
			}
			id[e.index] = assigned[old]
		}
	}

	// Choose the first input column of each final class and compact
	// its residuals in place. Preserve physical column membership.
	clear(assigned)
	keep := make([]bool, t.q)
	count := 0
	for j, old := range id {
		if assigned[old] == 0 {
			keep[j] = true
			if t.base != nil {
				t.base[count] = t.base[j]
			}
			count++
			assigned[old] = count
		}
		id[j] = assigned[old] - 1
	}
	if count == t.q {
		return
	}
	for j, b := range t.id {
		t.id[j] = id[b]
	}
	n := 0
	for i := 0; i+1 < len(t.offset); i++ {
		row := t.row(i)
		t.offset[i] = n
		for _, e := range row {
			if keep[e.index] {
				t.entries[n] = frontierEntry{id[e.index], e.value}
				n++
			}
		}
	}
	t.offset[len(t.offset)-1] = n
	t.entries = t.entries[:n]
	t.q = count
	if t.base != nil {
		t.base = t.base[:count]
	}
}
