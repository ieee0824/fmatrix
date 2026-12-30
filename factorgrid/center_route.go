package factorgrid

import "math/bits"

// Keys are distinct and their masks are nondecreasing within each
// offset. As low coordinates are removed a key is represented by the
// first member of its surviving class. It merges at most once. If its
// immediate predecessor has a different mask, the highest differing
// bit is exactly when their remaining masks first agree.
type centerRoute struct {
	merge   []uint8 // index of the bit removed when this key disappears, or 64
	target  []int   // representative absorbing it
	live    [65]int // group count after the first k bits have been removed
	start   [65]int
	members []int // grouped by bit, before its removal
}

func centerEvents(x uint64, until uint8) uint64 {
	if until == 64 {
		return x
	}
	return x & (uint64(1)<<(until+1) - 1)
}

// route skips whole stretches with no incident group. Record the
// selected groups once per bit. On each offset's stack, every
// predecessor traversed by the while-loop is permanently popped.
func (c *centerCompiler) route(z []centerLabel) *centerRoute {
	a := &centerRoute{merge: make([]uint8, len(z)), target: make([]int, len(z))}
	var last [129]int
	var count uint64
	a.live[0] = len(z)
	for i, t := range z {
		j := last[t.offset+64] - 1
		d := uint8(64)
		if j >= 0 {
			d = uint8(bits.Len64(t.mask^z[j].mask) - 1)
			for a.merge[j] < d {
				j = a.target[j]
			}
			a.live[d+1]--
		}
		a.merge[i], a.target[i] = d, j
		last[t.offset+64] = i + 1
		count += uint64(bits.OnesCount64(centerEvents(t.mask, d)))
	}
	if !c.spend(count) {
		return nil
	}
	for i, t := range z {
		for m := centerEvents(t.mask, a.merge[i]); m != 0; m &= m - 1 {
			a.start[bits.TrailingZeros64(m)+1]++
		}
	}
	for i := 1; i <= 64; i++ {
		a.live[i] += a.live[i-1]
		a.start[i] += a.start[i-1]
	}
	a.members = make([]int, int(count))
	cursor := a.start
	for i, t := range z {
		for m := centerEvents(t.mask, a.merge[i]); m != 0; m &= m - 1 {
			bit := bits.TrailingZeros64(m)
			a.members[cursor[bit]] = i
			cursor[bit]++
		}
	}
	return a
}

func (a *centerRoute) at(bit int) []int { return a.members[a.start[bit]:a.start[bit+1]] }

// The selected branch receives the same offsets as the original
// problem and only coordinates strictly beyond the split.
func centerSelected(z []centerLabel, ids []int, bit int) []centerLabel {
	x := make([]centerLabel, len(ids))
	keep := ^uint64(0) << (bit + 1)
	for j, i := range ids {
		x[j] = z[i]
		x[j].mask &= keep
	}
	return x
}
