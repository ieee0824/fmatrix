package factorgrid

// Return a distinct endpoint for the start or end of a WALK.
func carryOther(a []uint32, x uint32) uint32 {
	if a[0] == x {
		return a[1]
	}
	return a[0]
}

// Rebuild the chosen labels from right to left. If the best suffix
// finishes with the forbidden label, the runner-up finishes with a
// different label and still reaches the chosen start.
func (a carryInput) walk(trace []carryTrace, begin, end int, path []uint32) {
	n := end - begin
	path[n] = 0
	for j := n - 1; j >= 1; j-- {
		v := trace[begin+j].walk
		if v[0] == path[j+1] {
			path[j] = v[1]
		} else {
			path[j] = v[0]
		}
	}
	path[0] = carryOther(a.list(begin), path[1])
	path[n] = carryOther(a.list(end-1), path[n-1])
}

// Find two consecutive addresses in the indicated direction using
// scratch shared by all shifted walks.
func carryAdjacent(a []uint32, step int, seen []bool) uint32 {
	for _, x := range a {
		seen[x] = true
	}
	var id uint32
	for _, x := range a {
		y := int(x) + step
		if y > 0 && y < len(seen) && seen[y] {
			id = x
			break
		}
	}
	for _, x := range a {
		seen[x] = false
	}
	return id
}

// Start with the seed, if any. Each remaining line stores the fresh
// terms only, with the next WALK operand first. Reproduce implied IDs
// in the same order as the executor so transpose marks are exact.
func (a carryInput) emit(dst []uint32, trace []carryTrace, begin int, r carryRun, path []uint32, seen []bool) []uint32 {
	end := begin + r.count()
	shape, step := r.form().shape(), r.form().step()
	first := a.list(begin)
	if shape == carryPlain && step == 0 {
		return append(dst, a.refs[a.offset[begin]:a.offset[end]]...)
	}
	var seed uint32
	switch shape {
	case carryFan:
		seed = trace[end-1].pin
	case carryWalk:
		if step == 0 {
			a.walk(trace, begin, end, path)
		} else {
			path[0] = carryAdjacent(first, step, seen)
			path[1] = uint32(int(path[0]) + step)
		}
		seed = path[0]
	case carryOnly, carryChain:
		if step == 0 {
			seed = first[0]
		} else {
			// All but one old ID are matched. The next row's
			// operand referring to this result is excluded.
			for _, x := range first {
				seed ^= x
			}
			for _, x := range a.list(begin + 1) {
				if int(x) != a.base+begin {
					seed ^= uint32(int(x) - step)
				}
			}
		}
	}
	if shape != carryPlain {
		dst = append(dst, seed)
	}
	width := r.arity()
	if shape != carryPlain {
		width--
	}
	for i := begin; i < end; i++ {
		if step != 0 && i > begin {
			for _, x := range dst[len(dst)-width:] {
				dst = append(dst, uint32(int(x)+step))
			}
			continue
		}
		skip, next := seed, uint32(0)
		switch shape {
		case carryWalk:
			skip, next = path[i-begin], path[i-begin+1]
			dst = append(dst, next)
		case carryOnly, carryChain:
			if i > begin {
				skip = uint32(a.base + i - 1)
			}
		}
		for _, x := range a.list(i) {
			if x != skip && x != next {
				dst = append(dst, x)
			}
		}
	}
	return dst
}

func compileCarry[T tapeIndex](p *MergeTape, l tapeLists[T]) *MergeCarry {
	a := carryInputOf(p, l)
	trace, price := a.optimize(p.layout.IndexBits)
	z := MergeCarryLayout{Base: p.layout.Mode, IndexBits: p.layout.IndexBits,
		Named: a.named, Original: len(a.refs), Reads: price.reads, SkippedStores: price.saved}
	widest := 0
	for i := len(trace); i > 0; {
		r := trace[i-1].run
		z.Runs++
		z.References += r.indices()
		if r.form().step() != 0 {
			z.Strided += r.count()
		}
		switch r.form().shape() {
		case carryFan:
			z.Fan += r.count()
		case carryWalk:
			z.Walk += r.count()
			if r.form().step() == 0 {
				widest = max(widest, r.count())
			}
		case carryOnly, carryChain:
			z.Chain += r.count()
		}
		i -= r.count()
	}
	runs := make([]carryRun, z.Runs)
	end := len(trace)
	for i := len(runs) - 1; i >= 0; i-- {
		runs[i] = trace[end-1].run
		end -= runs[i].count()
	}
	expanded := make([]uint32, 0, z.Reads)
	path := make([]uint32, max(2, widest+1))
	seen := make([]bool, p.WorkLen())
	begin := 0
	for _, r := range runs {
		expanded = a.emit(expanded, trace, begin, r, path, seen)
		begin += r.count()
	}
	if len(expanded) != z.Reads {
		panic("carry: incorrect expansion")
	}

	// Reuse the immutable scale and coefficient arrays only. The
	// original tape can still be selected as the fallback.
	q := *p
	q.runs = nil
	q.short = tapeLists[uint16]{}
	q.long = tapeLists[uint32]{}
	q.layout.Headers = 0
	q.layout.Runs = 0
	q.layout.References = z.References
	q.mark(tapeStream{slots: p.WorkLen(), refs: expanded})
	if z.IndexBits == 16 {
		q.short.refs = carryPack[uint16](expanded, runs, z.References)
	} else {
		q.long.refs = carryPack[uint32](expanded, runs, z.References)
	}
	return &MergeCarry{tape: &q, runs: runs, layout: z}
}

func carryPack[T tapeIndex](expanded []uint32, runs []carryRun, n int) []T {
	ids := make([]T, 0, n)
	for _, r := range runs {
		for _, x := range expanded[:r.indices()] {
			ids = append(ids, T(x))
		}
		expanded = expanded[r.reads():]
	}
	return ids
}
