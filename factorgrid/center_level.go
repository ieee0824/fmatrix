package factorgrid

import "math/bits"

// For s points, b_s is the least power of two whose square >= s+1.
func centerSizeExp(s int) int { return (bits.Len(uint(s)) + 1) / 2 }

// phi4(T) = 4 sum_{j : n_T <= 2^j b_s} 2^-floor(j/12), with phi4(empty)=0.
// With at most 2^28 appearances, all the scaled values are integers.
func centerLevelValue(s, n int) uint8 {
	if s == 0 {
		return 0
	}
	j := max(0, bits.Len(uint(n-1))-centerSizeExp(s))
	return uint8(24-j%12) << (2 - j/12)
}

type centerLevelCell struct {
	phi4 uint8
	dev  int8 // offset(L) - 2*offset(T), including all fixed points of L
}
type centerLevelLabel struct {
	active uint64
	size   int
	table  []centerLevelCell
}

func (c *centerCompiler) levelLabels() []centerLevelLabel {
	total := 0
	for _, side := range [][]centerLabel{c.rows, c.cols} {
		for _, x := range side {
			s := bits.OnesCount64(x.mask)
			if s == 64 || !c.spend(uint64(1)<<s) {
				c.full = true
				return nil
			}
			total += 1 << s
		}
	}
	labels := make([]centerLevelLabel, 0, len(c.rows)+len(c.cols))
	masks := make([]uint64, total)
	cells := make([]centerLevelCell, total)
	head := 0
	for side, z := range [][]centerLabel{c.rows, c.cols} {
		own, other := c.p, c.q
		if side == 1 {
			own, other = other, own
		}
		for _, x := range z {
			s := bits.OnesCount64(x.mask)
			end := head + (1 << s)
			label := centerLevelLabel{active: x.mask, size: s, table: cells[head:end:end]}
			label.table[0].dev = int8(x.offset)
			length := 1
			for m := x.mask; m != 0; m &= m - 1 {
				e := m & -m
				var a int8
				if e&other != 0 {
					a = 1
					if e&own != 0 {
						a = -1
					}
				}
				for j := range length {
					masks[head+length+j] = masks[head+j] | e
					label.table[length+j].dev = label.table[j].dev - 2*a
				}
				length *= 2
			}
			labels = append(labels, label)
			head = end
		}
	}
	ids := linearOrder(total, func(i int) uint64 { return masks[i] })
	for len(ids) > 0 {
		t := masks[ids[0]]
		n := 1
		for n < len(ids) && masks[ids[n]] == t {
			n++
		}
		phi := centerLevelValue(bits.OnesCount64(t), n)
		for _, i := range ids[:n] {
			cells[i].phi4 = phi
		}
		ids = ids[n:]
	}
	return labels
}

type centerMoments struct{ phi, z, w int64 }

// Update point scores with one label. All coordinates' marginals are
// computed by successively summing adjacent pairs, in total linear work.
// Scale the cost by 512: b_u <= 8 and floorPowerOfTwo(v) <= 16.
// Each unit cost is bounded by 512*2^u*2*8*28*28*24, so even the sum
// over all <=27 points and all labels (sum 2^u <= 2^28) fits in int64.
func (l *centerLevelLabel) score(scores *[64]int64, sign int64, scratch []centerMoments) {
	v := bits.OnesCount64(l.active)
	if v == 0 {
		return
	}
	ell := l.size - v
	b := int64(1) << centerSizeExp(l.size)
	scale := (int64(ell+1) << ((13*ell + 15) / 16)) * (128 / b)
	work := scratch[:len(l.table)]
	for i, s := range l.table {
		phi, z := int64(s.phi4), int64(s.dev)
		work[i] = centerMoments{phi, z * phi, (b*b + z*z) * phi}
	}
	var total int64
	for m, pos := l.active, 0; m != 0; m, pos = m&(m-1), pos+1 {
		a := int64(l.table[0].dev-l.table[1<<pos].dev) / 2
		var value int64
		for j := range len(work) / 2 {
			x, y := work[2*j], work[2*j+1]
			value += y.w - x.w + 4*a*(x.z-a*x.phi)
			work[j] = centerMoments{x.phi + y.phi, x.z + y.z, x.w + y.w}
		}
		work = work[:len(work)/2]
		cost := scale * value
		total += cost
		scores[bits.TrailingZeros64(m)] += sign * cost
	}
	bound := total >> (bits.Len(uint(v)) - 1)
	for m := l.active; m != 0; m &= m - 1 {
		scores[bits.TrailingZeros64(m)] -= sign * bound
	}
}

// Fix the point at the end of the order. Future maximal elements
// occur only in those cells where the fixed point was absent.
func (l *centerLevelLabel) drop(point uint64) {
	block := 1 << bits.OnesCount64(l.active&(point-1))
	for j := 0; j < len(l.table)/2; j += block {
		copy(l.table[j:j+block], l.table[2*j:2*j+block])
	}
	l.table = l.table[:len(l.table)/2]
	l.active &^= point
}

// Return the new location of each original point. Only incident
// labels need to be touched when a point is fixed. Inactive points
// keep their positions and the two centers keep their joint count.
func (c *centerCompiler) levelOrder() (order [64]uint8) {
	labels := c.levelLabels()
	if c.full {
		return
	}
	var byBit [64][]int
	var scores [64]int64
	var active uint64
	largest := 0
	for i, l := range labels {
		largest = max(largest, len(l.table))
		active |= l.active
		for m := l.active; m != 0; m &= m - 1 {
			j := bits.TrailingZeros64(m)
			byBit[j] = append(byBit[j], i)
		}
	}
	scratch := make([]centerMoments, largest)
	for i := range labels {
		labels[i].score(&scores, 1, scratch)
	}
	for i := range order {
		order[i] = uint8(i)
	}
	slots := active
	for active != 0 {
		// Sum of the active scores is nonpositive. Break ties by the
		// original bit number, not by a map traversal.
		i := bits.TrailingZeros64(active)
		for m := active; scores[i] > 0; {
			m &= m - 1
			if m == 0 {
				panic("factorgrid: invalid level score")
			}
			i = bits.TrailingZeros64(m)
		}
		e := uint64(1) << i
		order[i] = uint8(bits.Len64(slots) - 1)
		slots &^= uint64(1) << order[i]
		active &^= e
		for _, j := range byBit[i] {
			l := &labels[j]
			l.score(&scores, -1, scratch)
			l.drop(e)
			l.score(&scores, 1, scratch)
		}
	}
	return
}
func centerPermute(x uint64, order [64]uint8) uint64 {
	var y uint64
	for ; x != 0; x &= x - 1 {
		y |= uint64(1) << order[bits.TrailingZeros64(x)]
	}
	return y
}
func (c *centerCompiler) guided() (*Centered, error) {
	order := c.levelOrder()
	if c.full {
		return nil, ErrCenterLimit
	}
	for _, side := range [][]centerLabel{c.rows, c.cols} {
		for i := range side {
			side[i].mask = centerPermute(side[i].mask, order)
		}
	}
	c.p, c.q = centerPermute(c.p, order), centerPermute(c.q, order)
	return c.cutProduct(centerUnit{c: c})
}
