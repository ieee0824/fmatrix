package factorgrid

import "math/bits"

// A stream consumes one logical value at a time, in colex order
// on the way down and in reverse colex order on the way back up.
// Negative entries mark physical copies before the end of a group.
type bandStream struct {
	data            []int64
	width, col, pos int
	groups          []place
	accumulate      bool
}

func (s *bandStream) pull() int64 {
	i := s.pos
	if s.groups == nil {
		s.pos++
		return s.data[i*s.width+s.col]
	}
	a := s.groups[i]
	x := s.data[a.index()*s.width+s.col] * a.scale
	for a.word < 0 {
		i++
		a = s.groups[i]
		x += s.data[a.index()*s.width+s.col] * a.scale
	}
	s.pos = i + 1
	return x
}

func (s *bandStream) put(x int64) {
	i := s.pos - 1
	if s.groups == nil {
		j := i*s.width + s.col
		if s.accumulate {
			x += s.data[j]
		}
		s.data[j] = x
		s.pos = i
		return
	}
	for {
		a := s.groups[i]
		j := a.index()*s.width + s.col
		z := a.scale * x
		if s.accumulate {
			z += s.data[j]
		}
		s.data[j] = z
		if i == 0 || s.groups[i-1].word >= 0 {
			break
		}
		i--
	}
	s.pos = i
}

// Reverse the map while the original labels are still available.
// The number of retained entries remains the physical length.
func streamGroups(a []place, n int) []place {
	if len(a) == 0 {
		return nil
	}
	pos := make([]int, n)
	for _, v := range a {
		pos[v.index()]++
	}
	for i := 1; i < n; i++ {
		pos[i] += pos[i-1]
	}
	out := make([]place, len(a))
	for i := len(a) - 1; i >= 0; i-- {
		v := a[i]
		t := v.index()
		pos[t]--
		word := i
		if v.word < 0 {
			word = ^i
		}
		out[pos[t]] = place{word, v.scale}
	}
	return out
}

// A frame at depth d has local weight a-d. P[d+t] holds the
// beginning of the local degree t. The upper requested degree
// always begins at 0. Every call uses only the caller's arrays.
type bandWalk struct {
	degreeBand
	valuesBuf, stack, offset, spareAt, row, route []int64
	io                                            *bandStream
	cursor                                        int
}

func (b degreeBand) walker(work []int64, io *bandStream) bandWalk {
	v, c := work[:b.values+b.spare], work[b.values+b.spare:b.work()]
	a, u := b.weight+1, b.hi+1
	w := bandWalk{degreeBand: b, valuesBuf: v,
		stack: c[:a], offset: c[a : 2*a], spareAt: c[2*a : 3*a],
		row: c[3*a : 3*a+u], route: c[3*a+u : 3*a+2*u], io: io}
	w.lengths(b.k, b.hi)
	at := int64(0)
	for t := b.hi; t >= b.lo; t-- {
		w.offset[t] = at
		at += w.row[t]
	}
	if b.hi > 0 {
		for d := 2; d <= b.weight-b.hi; d++ {
			w.spareAt[d] = at
			z, _ := bandChoose(b.k-d, b.hi-1)
			at += int64(z)
		}
	}
	w.route[b.hi] = 0
	w.stack[0] = int64(b.k)
	return w
}

// All row values are bounded by the checked root order.
func (w *bandWalk) lengths(n, hi int) {
	w.row[0] = 1
	for t := 1; t <= hi; t++ {
		h, l := bits.Mul(uint(w.row[t-1]), uint(n-t+1))
		q, _ := bits.Div(h, l, uint(t))
		w.row[t] = int64(q)
	}
}
