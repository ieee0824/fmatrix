package factorgrid

// Compute T_j(X) = sum_Y choose(|X intersect Y|,j) x(Y), j=0..d.
// One downward traversal supplies every degree. The upward traversals
// consume them one at a time, in increasing order. The reclaimed tail
// is scratch for the very next traversal. T_r is simply x.
type moments struct {
	down       degreeBand
	single     []degreeBand
	work, adds int
}

func planMoments(k, r, d int) (moments, bool) {
	a, ok := planBand(k, r, 0, d)
	if !ok || d >= r {
		return moments{}, false
	}
	u := moments{down: a, single: make([]degreeBand, d+1), work: a.work(), adds: a.downAdds}
	at := a.values
	for t := 0; t <= d; t++ {
		b, valid := planBand(k, r, t, t)
		if !valid {
			return moments{}, false
		}
		at -= b.values
		if at > maxBandWords-b.work() || u.adds > maxBandInt-b.upAdds {
			return moments{}, false
		}
		u.single[t] = b
		u.work = max(u.work, at+b.work())
		u.adds += b.upAdds
	}
	return u, true
}

// Slot indices refer to length-m blocks of a vertical stack of
// matrices. nil selects consecutive slots. T_0 is constant.
func (u *moments) expand(y, x []int64, width, col int, slots []int, work []int64) {
	src := bandStream{data: x, width: width, col: col}
	u.expandSource(y, width, col, slots, work, &src)
}

func (u *moments) expandSource(y []int64, width, col int, slots []int, work []int64, src *bandStream) {
	u.down.apply(src, work, false)
	at := u.down.values
	n := u.down.order * width
	for j, b := range u.single {
		at -= b.values
		start := j * n
		if slots != nil {
			start = slots[j] * n
		}
		dst := bandStream{data: y[start : start+n], width: width, col: col}
		b.apply(&dst, work[at:], true)
	}
}

// Transpose the stack. Each degree has a different input block.
// This time fill the band from the front, starting at degree d,
// then transpose the entire band once. The output may already
// contain the identity contribution.
func (u *moments) reduce(dst *bandStream, x []int64, width, col int, work []int64) {
	n := u.down.order * width
	at := 0
	for j := len(u.single) - 1; j >= 0; j-- {
		b := u.single[j]
		src := bandStream{data: x[j*n : (j+1)*n], width: width, col: col}
		b.apply(&src, work[at:], false)
		at += b.values
	}
	u.down.apply(dst, work, true)
}
