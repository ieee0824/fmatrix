//go:build armprobe || chainbench

package blockdot

import (
	"math"
	"slices"
	"unsafe"
)

// PartialDict4 only stores the selected plan. The two packed operands,
// if both present, use the same right table. The ID stream carries a
// persistent change or a correction of one row, each with either sign.
type PartialDict4 struct {
	m, k              int
	local, dictionary *Octets4
	events, counts    []uint16
	degree            int
}

func (q *PartialDict4) Bytes() int {
	size := 2 * (len(q.events) + len(q.counts))
	if q.local != nil {
		size += q.local.Bytes()
	}
	if q.dictionary != nil {
		size += q.dictionary.Bytes()
	}
	return size
}
func (q *PartialDict4) WorkLen4() int {
	if q.dictionary == nil {
		return q.local.WorkLen4()
	}
	return q.dictionary.WorkLen4() + 4*q.Classes()
}
func (q *PartialDict4) Classes() int {
	if q.dictionary == nil {
		return 0
	}
	return q.dictionary.p.m
}
func (q *PartialDict4) References() int { return len(q.events) }
func (q *PartialDict4) Mixed() bool     { return q.dictionary != nil && q.local != nil }
func (q *PartialDict4) Records() int {
	n := 0
	if q.dictionary != nil {
		n += q.dictionary.Records()
	}
	if q.local != nil {
		n += q.local.Records()
	}
	return n
}
func (q *PartialDict4) DensePairs() int {
	if q.local == nil {
		return 0
	}
	return q.local.p.DensePairs()
}
func (q *PartialDict4) Groups() int {
	n := 0
	if q.dictionary != nil {
		n += q.dictionary.Groups()
	}
	if q.local != nil {
		n += q.local.Groups()
	}
	return n
}
func (q *PartialDict4) Checksum() uint32 {
	h := uint32(2166136261)
	add := func(v uint32) { h = (h ^ v) * 16777619 }
	for _, v := range []int{q.m, q.k, q.degree, q.Classes(), len(q.events)} {
		add(uint32(v))
	}
	for _, block := range []*Octets4{q.local, q.dictionary} {
		if block == nil {
			add(0)
			continue
		}
		add(uint32(block.p.m))
		for _, words := range [][]uint32{block.p.desc, block.p.outside, block.p.sparse} {
			for _, v := range words {
				add(v)
			}
		}
		for _, v := range block.p.dense {
			add(uint32(uint8(v)))
		}
	}
	for _, words := range [][]uint16{q.counts, q.events} {
		for _, v := range words {
			add(uint32(v))
		}
	}
	return h
}

// Create one event stream per output row. Each class contributes at
// most one event to a row, so 16-bit counts cover the 14-bit ID space.
func (q *PartialDict4) schedule(dict []incidenceClass) {
	count := make([]uint16, q.m)
	total := 0
	for _, c := range dict {
		total += partialEvents(c.rows, q.m, func(i int, _ uint16) { count[i]++ })
	}
	q.events = make([]uint16, total)
	cursor := make([]int, q.m)
	degree := int(count[0])
	n := 0
	for i, v := range count {
		if int(v) != degree {
			degree = -1
		}
		cursor[i] = n
		n += int(v)
	}
	if degree < 0 {
		q.counts = count
	} else {
		q.degree = degree
	}
	for id, c := range dict {
		partialEvents(c.rows, q.m, func(i int, kind uint16) {
			q.events[cursor[i]] = uint16(id) | kind
			cursor[i]++
		})
	}
}

// Form the unshared row lists without a dense copy of the input.
// The source row is also the representative row used by Factors4.pack.
func partialRemainders(unshared []incidenceClass, m int) []incidenceClass {
	lengths := make([]int, m)
	total := 0
	for _, c := range unshared {
		for _, i := range c.rows {
			lengths[i] += len(c.slots)
		}
		total += len(c.rows) * len(c.slots)
	}
	slots := make([]uint16, total)
	ids := make([]uint16, m)
	out := make([]incidenceClass, m)
	for i, n := range lengths {
		ids[i] = uint16(i)
		out[i] = incidenceClass{rows: ids[i : i+1], slots: slots[:0:n]}
		slots = slots[n:]
	}
	for _, c := range unshared {
		for _, i := range c.rows {
			out[i].slots = append(out[i].slots, c.slots...)
		}
	}
	for _, row := range out {
		slices.Sort(row.slots)
	}
	return out
}

func partialDirect(a []int8, m, k int) (*PartialDict4, error) {
	base, err := PackOctets4(a, m, k, RightPaired8)
	if err != nil {
		return nil, err
	}
	return &PartialDict4{m: m, k: k, local: base}, nil
}

// PackPartialDict4 minimizes a transfer proxy over fixed incidence
// classes, then enforces a non-increasing retained-plus-work byte cap.
// The cap is for a prepared product, not temporary planning space.
func PackPartialDict4(a []int8, m, k int) (*PartialDict4, error) {
	if !validShared(a, m, k) || !panelShape(m, k) || m > 1<<16 || k%4 != 0 || m > (math.MaxInt/4-k-1)/(k+32) {
		return nil, ErrShape
	}
	if m == 1 {
		return partialDirect(a, m, k)
	}
	cs, err := findIncidences(a, m, k)
	if err != nil {
		// The incidence table outgrew its 16-bit ID space.
		return partialDirect(a, m, k)
	}
	chosen, _ := selectPartial(cs, m, partialLimit)
	if chosen == nil {
		return partialDirect(a, m, k)
	}

	// Stable for dictionary IDs. Local slots will be sorted per row.
	originalPairs, d := 0, 0
	for i, c := range cs {
		originalPairs += len(c.rows) * len(c.slots)
		if chosen[i] {
			cs[d], cs[i] = cs[i], cs[d]
			d++
		}
	}
	dict, local := cs[:d], cs[d:]
	q := &PartialDict4{m: m, k: k}
	q.schedule(dict)
	pack := Factors4{k: k}
	pack.pack(a, dict, RightPaired8)
	q.dictionary = pack.parts
	if len(local) > 0 {
		pack.pack(a, partialRemainders(local, m), RightPaired8)
		q.local = pack.parts
	}

	// Even dense runs store two bytes per occupied pair. Descriptors
	// cost four bytes per row and segment. If this lower bound suffices,
	// avoid constructing a second packed matrix just to price the cap.
	segments := (k/2 + sliceSlots - 1) / sliceSlots
	lower := 4*m*segments + 2*originalPairs
	needed := q.Bytes() + 16*d // both candidates have the same right table
	if needed <= lower {
		return q, nil
	}
	baseline, err := partialDirect(a, m, k)
	if err != nil || needed > baseline.Bytes() {
		return baseline, err
	}
	return q, nil
}

func (q *PartialDict4) split(work []uint32) ([]uint32, []int32) {
	n := q.dictionary.WorkLen4()
	return work[:n:n], unsafe.Slice((*int32)(unsafe.Pointer(&work[n])), 4*q.Classes())
}

// Signed intermediate carries may temporarily include classes from
// a one-row hole, even if those slots have different weights there.
// int32 operations preserve the low 32 bits. After all corrections the
// full dot product fits the signed range by validShared's bound.
func (q *PartialDict4) restore(dst, partial []int32) {
	var x0, x1, x2, x3 int32
	start := 0
	for i := range q.m {
		d := q.degree
		if q.counts != nil {
			d = int(q.counts[i])
		}
		row := dst[4*i : 4*i+4]
		var y0, y1, y2, y3 int32
		if q.local != nil {
			y0, y1, y2, y3 = row[0], row[1], row[2], row[3]
		}
		for _, code := range q.events[start : start+d] {
			h := 4 * int(code&(partialLimit-1))
			v := partial[h : h+4]
			sign := int32(int16(code)) >> 31
			a, b := (v[0]^sign)-sign, (v[1]^sign)-sign
			c, e := (v[2]^sign)-sign, (v[3]^sign)-sign
			if code&partialTransient == 0 {
				x0 += a
				x1 += b
				x2 += c
				x3 += e
			} else {
				y0 += a
				y1 += b
				y2 += c
				y3 += e
			}
		}
		start += d
		row[0], row[1], row[2], row[3] = x0+y0, x1+y1, x2+y2, x3+y3
	}
}
