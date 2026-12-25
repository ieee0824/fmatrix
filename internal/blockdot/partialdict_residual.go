//go:build armprobe || chainbench

package blockdot

// Route each unshared class to its next row, reusing its unused hash link.
// The heads use one-based IDs and zero as a sentinel. At least one of the
// original 65536 possible classes was selected, leaving at most 65535.
// A cursor is the current index in c.rows, never a one-past-end index.
//
// Unlike building per-row copies of the residual slots, this takes just
// one row of occupancy masks and two bytes per row and residual class.
// Two passes compute the exact size and emit the same stream as Factors4.
func packPartialResidual(a []int8, cs []incidenceClass, m, k int) *Octets4 {
	slots := k / 2
	segments := (slots + sliceSlots - 1) / sliceSlots
	p := &Patch4{Slice4: Slice4{m: m, k: k, slots: slots, stride: (slots + 7) &^ 7}}
	q := &Octets4{p: p, mode: RightPaired8}
	p.desc = make([]uint32, m*segments)
	masks := make([]slotMask, segments)
	heads := make([]uint16, m)
	cursor := make([]uint16, len(cs))
	size := 0
	for pass := range 2 {
		if pass == 1 {
			p.sparse = make([]uint32, size)
			clear(cursor)
		}
		out := p.sparse
		for j := range cs {
			c := &cs[j]
			i := c.rows[0]
			c.next = int(heads[i])
			heads[i] = uint16(j + 1)
		}
		for i := range m {
			var counts [65536 / sliceSlots]uint16
			clear(masks)
			for id := heads[i]; id != 0; {
				j := int(id) - 1
				c := &cs[j]
				tail := uint16(c.next)
				for _, slot := range c.slots {
					h, x := int(slot)/sliceSlots, int(slot)%sliceSlots
					masks[h][x>>5] |= 1 << uint(x&31)
					counts[h]++
				}
				pos := int(cursor[j]) + 1
				if pos < len(c.rows) {
					cursor[j] = uint16(pos)
					next := c.rows[pos]
					c.next = int(heads[next])
					heads[next] = id
				}
				id = tail
			}
			heads[i] = 0
			desc := p.desc[i*segments : (i+1)*segments]
			for h, count := range counts[:segments] {
				n := int(count)
				if n == 0 {
					continue
				}
				base := h * sliceSlots
				width := min(sliceSlots, slots-base)
				if pass == 0 {
					g := rightScan(&masks[h], nil, width, nil)
					desc[h] = uint32(g<<16 | (n - 8*g))
					q.records += n
					q.groups += g
					size += n - n/8 - g
					continue
				}
				g := int(desc[h] >> 16)
				words := n - n/8 - g
				buf := frameBuffer{mode: RightPaired8, fast: out[:6*g], out: out[6*g : words]}
				start := i*k + 2*base
				buf.writeRight(a[start:start+2*width], &masks[h])
				out = out[words:]
			}
		}
		if len(out) != 0 {
			panic("blockdot: residual stream size")
		}
	}
	return q
}
