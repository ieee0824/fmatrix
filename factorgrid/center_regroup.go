package factorgrid

import "math/bits"

// A take can make previously different point memberships identical.
// The keep mask must be computed for this particular child: changing
// offsets, or applying a child mask to its parent, would be incorrect.
func centerRegroup(x, y []centerLabel, active uint64, step *[64]int) (uint64, *[64]int) {
	groups, n := centerMemberships(x, y, active)
	if n >= bits.OnesCount64(active) {
		return active, step
	}
	next := new([64]int)
	var keep uint64
	for _, g := range groups[:n] {
		sum := 0
		for m := g; m != 0; m &= m - 1 {
			sum += step[bits.TrailingZeros64(m)]
		}
		if sum != 0 {
			bit := bits.TrailingZeros64(g)
			next[bit] = sum
			keep |= uint64(1) << bit
		}
	}
	return keep, next
}

func (c *centerCompiler) regroup() (*Centered, error) {
	k := centerStride{c: c, base: 64 + bits.OnesCount64(c.p&c.q), step: new([64]int), table: new([129]int64)}
	for j := range k.step {
		k.step[j] = c.shift(uint64(1) << j)
	}
	for j := range k.table {
		k.table[j] = c.delta.term(0, 0, j-k.base)
	}
	return c.cutWeighted(k, 65, k.step)
}
