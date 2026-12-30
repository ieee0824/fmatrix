package factorgrid

import "math/bits"

// Coordinates with identical membership on each side turn on together
// in exactly the same row-column pairs. Refinement by one label splits
// each current block into the present and absent positions. Keep just
// its earliest coordinate and sum the signed shifts.
func centerMemberships(x, y []centerLabel, active uint64) ([64]uint64, int) {
	var groups [64]uint64
	groups[0] = active
	n := 1
	for _, z := range [][]centerLabel{x, y} {
		for _, x := range z {
			if n >= bits.OnesCount64(active) {
				break
			}
			for j := range n {
				if m := groups[j] & x.mask; m != 0 && m != groups[j] {
					groups[j] &^= m
					groups[n] = m
					n++
				}
			}
		}
	}
	return groups, n
}
func (c *centerCompiler) bundle() cutKernel {
	active := centerSupport(c.rows) & centerSupport(c.cols)
	groups, n := centerMemberships(c.rows, c.cols, active)
	if n >= bits.OnesCount64(active) {
		return centerUnit{c: c}
	}
	var stride [64]int
	var keep uint64
	base := bits.OnesCount64(c.p & c.q)
	for _, g := range groups[:n] {
		if shift := c.shift(g); shift != 0 {
			bit := bits.TrailingZeros64(g)
			keep |= uint64(1) << bit
			stride[bit] = shift
		}
	}
	for _, z := range [][]centerLabel{c.rows, c.cols} {
		for i := range z {
			z[i].mask &= keep
		}
	}
	// Unilateral offsets remain the ones computed on the full labels.
	k := centerStride{c: c, step: &stride, table: new([129]int64), base: 64 + base}
	for i := range k.table {
		k.table[i] = c.delta.term(0, 0, i-k.base)
	}
	return k
}

type centerStride struct {
	c     *centerCompiler
	step  *[64]int
	table *[129]int64
	base  int
}

// Form (E^w - 1) times the entire current profile. Every endpoint
// subsequently used by a physical pair is also a valid endpoint in
// the unbundled expansion, where all coordinates in the block agree.
func (k centerStride) take(bit int) cutKernel { return k.move(bit) }
func (k centerStride) move(bit int) centerStride {
	stride := k.step[bit]
	f := new([129]int64)
	for i, x := range k.table {
		if j := i + stride; j >= 0 && j < len(f) {
			f[i] = k.table[j] - x
		} else {
			f[i] = -x
		}
	}
	k.table = f
	return k
}

func (k centerStride) close(rows, cols []centerLabel) {
	c := k.c
	if !c.spend(uint64(len(rows)) * uint64(len(cols))) {
		return
	}
	for i, x := range rows {
		if c.full {
			return
		}
		y := x.value
		for _, v := range cols {
			pos := k.base + x.offset + v.offset
			for z := x.mask & v.mask; z != 0; z &= z - 1 {
				pos += k.step[bits.TrailingZeros64(z)]
			}
			y = c.add(y, c.scale(v.value, k.table[pos]))
		}
		rows[i].value = y
	}
}
