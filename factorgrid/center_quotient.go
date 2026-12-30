package factorgrid

import "math/bits"

// Each state is a restricted column. A leaf names an actual coefficient.
// An internal node names a pair of child classes. Zero is a distinguished
// class at every level. It never receives a sum or a slot.
type centerQuotient struct {
	row         int
	keys        []uint64
	left, right *centerQuotient
}

func centerClassIDs(keys []uint64) ([]uint64, []int) {
	order := linearOrder(len(keys), func(i int) uint64 { return keys[i] })
	var unique []uint64
	for _, i := range order {
		k := keys[i]
		if k == 0 {
			continue
		}
		if len(unique) == 0 || unique[len(unique)-1] != k {
			unique = append(unique, k)
		}
		keys[i] = uint64(len(unique))
	}
	// Reuse the order array for the map to physical columns or parent states.
	for i, k := range keys {
		order[i] = int(k)
	}
	return unique, order
}

func (c *centerCompiler) refineColumns(rows []int, z []centerLabel) (*centerQuotient, []int) {
	if !c.spend(uint64(len(z))) {
		return nil, nil
	}
	first, last := c.rows[rows[0]].mask^c.p, c.rows[rows[len(rows)-1]].mask^c.p
	d := bits.TrailingZeros64(first ^ last)
	prefix := uint64(1)<<d - 1
	tmp := make([]centerLabel, len(z))
	for i, v := range z {
		tmp[i] = centerLabel{mask: v.mask &^ prefix, offset: v.offset + bits.OnesCount64(v.mask&prefix&first)}
	}
	next, back := centerGroups(tmp, ^uint64(0))
	v := &centerQuotient{row: rows[0]}
	keys := make([]uint64, len(next))
	if d == 64 {
		base := bits.OnesCount64(c.p & c.q)
		for i, t := range next {
			keys[i] = uint64(c.delta.term(0, 0, t.offset-base))
		}
	} else {
		br := 0
		for c.rows[rows[br]].mask>>d&1 == c.p>>d&1 {
			br++
		}
		var a, b []int
		v.left, a = c.refineColumns(rows[:br], next)
		if c.full {
			return nil, nil
		}
		v.right, b = c.refineColumns(rows[br:], next)
		if c.full {
			return nil, nil
		}
		for i := range keys {
			keys[i] = uint64(a[i])<<32 | uint64(b[i])
		}
	}
	var to []int
	v.keys, to = centerClassIDs(keys)
	for i, j := range back {
		back[i] = to[j]
	}
	return v, back
}

func (c *centerCompiler) sendClasses(v *centerQuotient, sums []wire) {
	if c.full || len(v.keys) == 0 {
		return
	}
	if v.left == nil {
		var y wire
		for i, w := range v.keys {
			y = c.add(y, c.scale(sums[i], int64(w)))
		}
		c.rows[v.row].value = y
		return
	}
	left := make([]wire, len(v.left.keys))
	right := make([]wire, len(v.right.keys))
	for j, k := range v.keys {
		if a := int(k >> 32); a > 0 {
			left[a-1] = c.add(left[a-1], sums[j])
		}
		if b := int(uint32(k)); b > 0 {
			right[b-1] = c.add(right[b-1], sums[j])
		}
	}
	c.sendClasses(v.left, left)
	c.sendClasses(v.right, right)
}

// First propagate reachable histogram states downwards. Identify
// states with equal numerical column restrictions on the way up.
// Finally emit each live class sum once, from the root to the leaves.
func (c *centerCompiler) quotient() {
	rows := linearOrder(len(c.rows), func(i int) uint64 { return bits.Reverse64(c.rows[i].mask ^ c.p) })
	cols := make([]centerLabel, len(c.cols))
	for i, y := range c.cols {
		cols[i].mask = y.mask ^ c.q
	}
	root, index := c.refineColumns(rows, cols)
	if c.full {
		return
	}
	sums := make([]wire, len(root.keys))
	for i, j := range index {
		if j != 0 {
			sums[j-1] = c.add(sums[j-1], c.cols[i].value)
		}
	}
	c.sendClasses(root, sums)
}
