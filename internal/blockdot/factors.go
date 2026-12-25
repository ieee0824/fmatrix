//go:build armprobe || chainbench

package blockdot

import "unsafe"

// Factors4 represents A=P*T. P is a row list of unit coefficients;
// T has one row per distinct incidence class. It uses the same packed
// kernels as Octets4 without constructing dense intermediate operands.
type Factors4 struct {
	m, k   int
	parts  *Octets4
	ids    []uint16
	ends   []uint32 // nil for constant row degree
	degree int
}

func (q *Factors4) Bytes() int      { return q.parts.Bytes() + 2*len(q.ids) + 4*len(q.ends) }
func (q *Factors4) WorkLen4() int   { return q.parts.WorkLen4() + 4*q.Classes() }
func (q *Factors4) Records() int    { return q.parts.Records() }
func (q *Factors4) Groups() int     { return q.parts.Groups() }
func (q *Factors4) Classes() int    { return q.parts.p.m }
func (q *Factors4) References() int { return len(q.ids) }
func (q *Factors4) EndWords() int   { return len(q.ends) }

// Cross-check the serialized streams, including the dictionary boundaries.
func (q *Factors4) Checksum() uint32 {
	h := q.parts.Checksum()
	for _, v := range q.parts.p.desc {
		h = (h ^ v) * 16777619
	}
	for _, v := range q.ends {
		h = (h ^ v) * 16777619
	}
	for _, v := range q.ids {
		h = (h ^ uint32(v)) * 16777619
	}
	return h
}

func (q *Factors4) index(cs []incidenceClass) {
	cursor := make([]uint32, q.m)
	for _, c := range cs {
		for _, i := range c.rows {
			cursor[i]++
		}
	}
	degree := int(cursor[0])
	n := uint32(0)
	for i, d := range cursor {
		if int(d) != degree {
			degree = -1
		}
		cursor[i] = n
		n += d
	}
	q.ids = make([]uint16, n)
	for id, c := range cs {
		for _, i := range c.rows {
			q.ids[cursor[i]] = uint16(id)
			cursor[i]++
		}
	}
	if degree < 0 {
		q.ends = cursor
	} else {
		q.degree = degree
	}
}

// Return the prefix of a sorted slot list in a 4096-slot segment.
func segmentSlots(slots []uint16, first int) ([]uint16, []uint16) {
	n := 0
	for n < len(slots) && int(slots[n]) < first+sliceSlots {
		n++
	}
	return slots[:n], slots[n:]
}

func incidenceMask(mask *slotMask, present []uint16, first int) {
	clear(mask[:])
	for _, u := range present {
		x := int(u) - first
		mask[x>>5] |= 1 << uint(x&31)
	}
}

func (q *Factors4) pack(src []int8, cs []incidenceClass, mode int) {
	slots := q.k / 2
	segments := (slots + sliceSlots - 1) / sliceSlots
	p := &Patch4{Slice4: Slice4{m: len(cs), k: q.k, slots: slots}}
	q.parts = &Octets4{p: p, mode: mode}
	if len(cs) == 0 {
		return
	}
	p.stride = (slots + 7) &^ 7
	p.desc = make([]uint32, len(cs)*segments)
	var mask slotMask
	size := 0
	for i, c := range cs {
		rest := c.slots
		for h := 0; len(rest) > 0; h++ {
			base := h * sliceSlots
			present, tail := segmentSlots(rest, base)
			rest = tail
			n := len(present)
			if n == 0 {
				continue
			}
			q.parts.records += n
			g := n / 8
			desc := uint32(n)
			size += n
			if mode == RightPaired8 {
				incidenceMask(&mask, present, base)
				g = rightScan(&mask, nil, min(sliceSlots, slots-base), nil)
				size -= n/8 + g
				desc = uint32(g<<16 | (n - 8*g))
			}
			p.desc[i*segments+h] = desc
			q.parts.groups += g
		}
	}
	p.sparse = make([]uint32, size)
	out := p.sparse
	for i, c := range cs {
		// By construction this particular row contains all these slots,
		// with the required weights. Ignore its other slots.
		row := src[int(c.rows[0])*q.k:][:q.k]
		rest := c.slots
		for h := 0; len(rest) > 0; h++ {
			base := h * sliceSlots
			present, tail := segmentSlots(rest, base)
			rest = tail
			n := len(present)
			if n == 0 {
				continue
			}
			segment := row[2*base : min(q.k, 2*(base+sliceSlots))]
			if mode == Words8 {
				for j, u := range present {
					out[j] = slotRecord(segment, uint32(int(u)-base))
				}
				out = out[n:]
				continue
			}
			incidenceMask(&mask, present, base)
			g := int(p.desc[i*segments+h] >> 16)
			words := n - n/8 - g
			buf := frameBuffer{mode: mode, fast: out[:6*g], out: out[6*g : words]}
			buf.writeRight(segment, &mask)
			out = out[words:]
		}
	}
	if len(out) != 0 {
		panic("blockdot: incidence stream size")
	}
}

// PackFactors4 is an experimental exact plan. Slots and class ids are
// unsigned 16-bit indices. Both coefficient bytes may use the full range.
func PackFactors4(a []int8, m, k, mode int) (*Factors4, error) {
	if !validShared(a, m, k) || !panelShape(m, k) || k%4 != 0 || m > 1<<16 ||
		(mode != Words8 && mode != RightPaired8) {
		return nil, ErrShape
	}
	cs, err := findIncidences(a, m, k)
	if err != nil {
		return nil, err
	}
	q := &Factors4{m: m, k: k}
	if len(cs) > 0 {
		q.index(cs)
	}
	q.pack(a, cs, mode)
	return q, nil
}

// Reserve disjoint, word-aligned temporary output rows in the caller's
// workspace. The product kernels assign all four lanes before any read.
func (q *Factors4) split(w []uint32) ([]uint32, []int32) {
	n := q.parts.WorkLen4()
	return w[:n:n], unsafe.Slice((*int32)(unsafe.Pointer(&w[n])), 4*q.Classes())
}

func (q *Factors4) restore(dst, partial []int32) {
	if q.degree == 2 {
		addTwoClasses(dst, partial, q.ids)
		return
	}
	lo := 0
	for i := range q.m {
		hi := lo + q.degree
		if q.ends != nil {
			hi = int(q.ends[i])
		}
		var sum [4]int32
		for _, id := range q.ids[lo:hi] {
			off := 4 * int(id)
			v := partial[off : off+4]
			sum[0] += v[0]
			sum[1] += v[1]
			sum[2] += v[2]
			sum[3] += v[3]
		}
		copy(dst[4*i:4*i+4], sum[:])
		lo = hi
	}
}

func addTwoClasses(dst, partial []int32, ids []uint16) {
	for len(ids) > 0 {
		x, y := 4*int(ids[0]), 4*int(ids[1])
		a, b := partial[x:x+4], partial[y:y+4]
		dst[0], dst[1], dst[2], dst[3] = a[0]+b[0], a[1]+b[1], a[2]+b[2], a[3]+b[3]
		dst, ids = dst[4:], ids[2:]
	}
}
