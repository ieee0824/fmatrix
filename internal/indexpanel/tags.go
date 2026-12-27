//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && anchorprobe && tagsprobe)

package indexpanel

// TagOutcome describes the first-byte partition, not arbitrary partitions.
// TagUnknown leaves room for splitting at least one immutable tag.
type TagOutcome uint8

const (
	TagUnknown TagOutcome = iota
	TagSingle
	TagSolved
	TagOverflow
	TagStationary
	TagConflict
)

// Every edge stores T_i XOR T_parent. Roots store their negative size.
// Tags refer to an owner class, so at most 256 forest vertices are needed
// even with 65536 different left rows.
type tagLink struct {
	parent int
	offset peelMask
}
type tagForest [256]tagLink

func (f *tagForest) root(i int) (int, peelMask) {
	var d peelMask
	for f[i].parent >= 0 {
		p := f[i].parent
		if f[p].parent >= 0 {
			// Path halving with the offset of both edges composed.
			f[i].offset = anchorXor(f[i].offset, f[p].offset)
			f[i].parent = f[p].parent
		}
		d = anchorXor(d, f[i].offset)
		i = f[i].parent
	}
	return i, d
}

// T_i XOR T_j must equal diff. A nonzero discrepancy in a component
// proves that one word per tag cannot satisfy all rows.
func (f *tagForest) link(i, j int, diff peelMask) bool {
	a, x := f.root(i)
	b, y := f.root(j)
	z := anchorXor(anchorXor(x, y), diff)
	if a == b {
		return z == (peelMask{})
	}
	if f[a].parent > f[b].parent {
		a, b = b, a
	}
	f[a].parent += f[b].parent
	f[b] = tagLink{a, z}
	return true
}

func tagRemove(x, y peelMask) peelMask {
	return peelMask{x[0] &^ y[0], x[1] &^ y[1], x[2] &^ y[2], x[3] &^ y[3]}
}

func tagFree(x peelMask) peelMask {
	x[0] &^= 255
	return x
}

func (f *tagForest) assign(common []peelMask, shift *[256]peelMask) bool {
	var one, zero [256]peelMask
	for i, a := range common {
		root, d := f.root(i)
		free := tagFree(a)
		// T_i = T_root XOR d. Its bits outside free have to be 0.
		one[root] = anchorOr(one[root], tagRemove(d, free))
		for h := range d {
			zero[root][h] |= ^(d[h] | free[h])
		}
		if anchorAnd(one[root], zero[root]) != (peelMask{}) {
			return false
		}
	}
	for i := range common {
		root, d := f.root(i)
		shift[i] = anchorXor(one[root], d)
	}
	return true
}

func projectTags(first *peelTable, rows []peelMask) (peelTable, TagOutcome) {
	var mutable peelMask
	var f tagForest
	for i, a := range first.terms {
		mutable = anchorOr(mutable, tagFree(a))
		f[i].parent = -1
	}
	var tags, stationary anchorDict
	var owner [256]byte
	var initial, shifts [256]peelMask
	code := make([]byte, len(rows))
	ok := true
	for i, r := range rows {
		j := first.code[i]
		u := tagRemove(r, mutable)
		old := tags.n
		t := tags.lookup(u, true)
		if t < 0 {
			return peelTable{}, TagOverflow
		}
		if tagFree(first.terms[j]) == (peelMask{}) && stationary.lookup(r, true) < 0 {
			return peelTable{}, TagStationary
		}
		code[i] = byte(t)
		if t == old {
			owner[t], initial[t] = j, r
		} else if ok {
			ok = f.link(int(j), int(owner[t]), anchorXor(r, initial[t]))
		}
		if !ok && tags.n == 256 {
			return peelTable{}, TagConflict
		}
	}
	if !ok || !f.assign(first.terms, &shifts) {
		if tags.n == 256 {
			return peelTable{}, TagConflict
		}
		return peelTable{}, TagUnknown
	}
	// No table is changed until all constraints have been checked.
	for i, a := range first.terms {
		first.terms[i] = anchorXor(a, shifts[i])
	}
	for t := range tags.n {
		tags.terms[t] = anchorOr(initial[t], shifts[owner[t]])
	}
	return peelTable{tags.terms[:tags.n], code}, TagSolved
}

// PackTags is an exact left plan for binary inputs. After fixing the
// first byte, try one residual word per immutable projection. On failure
// either retain the first intersections or recompute the interval plan.
// The published fixed-shape solver has no workload-dependent cutoffs.
func PackTags(a []int8, m, k int, liveFallback bool) (*BitCutPlan, TagOutcome, error) {
	rows, _, err := peelRows(a, m, k)
	if err != nil {
		return nil, TagUnknown, err
	}
	var tables [16]peelTable
	first, active := anchorFirst(rows)
	tables[0] = first
	if active == (peelMask{}) {
		p, err := emitPeel(tables[:1], m, k)
		return p, TagSingle, err
	}
	second, status := projectTags(&tables[0], rows)
	if status == TagSolved {
		tables[1] = second
		p, err := emitPeel(tables[:2], m, k)
		return p, status, err
	}
	if liveFallback {
		p, err := PackSuffixes(a, m, k, SuffixLive)
		return p, status, err
	}
	n := 1
	for active != (peelMask{}) && n < k/8 {
		tables[n], active = peelTake(rows, active, k, 0, true)
		n++
	}
	if active != (peelMask{}) {
		return nil, status, ErrShape
	}
	p, err := emitPeel(tables[:n], m, k)
	return p, status, err
}
