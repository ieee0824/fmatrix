package lowbit

import "math"

// blockCounts records in how many distinct groups of sixteen a
// packed symbol occurs, counting repeats in the same group only once.
func blockCounts(data []int8) (cnt byteCounts) {
	var last [256]int
	for i, v := range data {
		j := uint8(v)
		group := i/16 + 1
		if last[j] != group {
			last[j] = group
			cnt[j]++
		}
	}
	return cnt
}

// BlockIndex reserves the last sixteen codes of a dictionary for a
// local table, replaced every sixteen packed bytes. Repeated symbols
// in a group share the same local entry. With bits=0 it selects the
// smallest payload, including direct tables and uncompressed storage.
// Forced widths must be 4..7. Fixed widths can expand the input.
func (l *Left) BlockIndex(bits int) (*IndexedLeft, error) {
	return l.blockIndex(bits, false)
}

// SharedIndex starts with the same order as BlockIndex and takes as
// many common entries as all groups permit. Up to sixteen codes in
// each table stay available for local values. Every encoded byte is
// still exact. The payload is never larger than BlockIndex(bits).
func (l *Left) SharedIndex(bits int) (*IndexedLeft, error) {
	return l.blockIndex(bits, true)
}

func (l *Left) blockIndex(bits int, shared bool) (*IndexedLeft, error) {
	if l == nil || l.m == 0 {
		return nil, ErrShape
	}
	if bits != 0 && (bits < 4 || bits > 7) {
		return nil, ErrIndexBits
	}
	cnt := blockCounts(l.data)
	order := cnt.order()
	t := len(l.data)
	var slots [8]int
	if shared {
		slots = requiredSlots(l.data, order)
	}
	best := indexPlan{bits: 8}
	size := int64(t)
	for b := 1; b <= 7; b++ {
		if bits != 0 && bits != b {
			continue
		}
		width := 1 << b
		q := indexPlan{bits: b, direct: len(order)}
		if len(order) > width {
			if b < 4 {
				continue
			}
			q.direct = width - 16
			if shared {
				q.direct = width - slots[b]
			}
			for _, v := range order[q.direct:] {
				q.literals += cnt[uint8(v)]
			}
		}
		// With a moving table we pay for the common prefix and
		// exactly 16 bytes of combined head and tail padding.
		c := int64(t/8)*int64(b) + int64(width)
		if q.literals > 0 {
			c += int64(q.direct+literalGuard-width) + int64(q.literals)
		}
		if bits != 0 || c < size {
			best, size = q, c
		}
	}
	if best.literals == 0 {
		return l.buildIndex(best, order, nil), nil
	}
	if best.literals > math.MaxInt32-literalGuard {
		return nil, ErrShape
	}
	return l.buildBlocks(best, order), nil
}

// LocalTable reports the number of codes used for each moving table.
// Zero means an ordinary dictionary (or the original packed matrix).
func (p *IndexedLeft) LocalTable() int {
	if p.local {
		return (1 << p.bits) - len(p.table)
	}
	return 0
}

func (l *Left) buildBlocks(q indexPlan, order []int8) *IndexedLeft {
	p := &IndexedLeft{
		layout: *l, bits: q.bits, local: true,
		table:   make([]int8, q.direct),
		code:    make([]byte, len(l.data)/8*q.bits),
		literal: make([]int8, q.literals+literalGuard),
	}
	p.layout.data = nil
	copy(p.table, order[:q.direct])
	var identity, inverse [256]byte
	for i := range inverse {
		identity[i] = byte(i)
		inverse[i] = 255
	}
	for j, v := range p.table {
		inverse[uint8(v)] = byte(j)
	}
	var buf [128]int8
	pad := literalGuard - p.LocalTable()
	pos := pad
	for start := 0; start < len(l.data); start += 128 {
		n := min(128, len(l.data)-start)
		for group := 0; group < n; group += 16 {
			init := pos
			src := l.data[start+group:][:16]
			for j, v := range src {
				id := inverse[uint8(v)]
				if id == 255 {
					id = byte(q.direct + pos - init)
					inverse[uint8(v)] = id
					p.literal[pos] = v
					pos++
				}
				buf[group+j] = int8(id)
			}
			for _, v := range p.literal[init:pos] {
				inverse[uint8(v)] = 255
			}
		}
		packIndex(p.code[start/8*q.bits:], buf[:n], &identity, q.bits)
	}
	if pos != q.literals+pad {
		panic("lowbit: inconsistent block counts")
	}
	return p
}

func (d *indexCursor) lookupBlocks(block []int8) {
	k := len(d.table)
	pad := literalGuard - ((1 << d.bits) - k)
	for len(block) > 0 {
		group := block[:16]
		n := 0
		for i, x := range group {
			id := int(x)
			if id < k {
				group[i] = d.table[id]
			} else {
				group[i] = d.literal[pad+id-k]
				n = max(n, id-k+1)
			}
		}
		d.literal = d.literal[n:]
		block = block[16:]
	}
}

// requiredSlots finds the shortest suffix of local codes for each
// width, holding the common dictionary order fixed. A group with d
// distinct local values needs at least d slots. Growing the suffix
// can evict common values, so repeat until the group fits. A previous
// group can never stop fitting: adding a slot evicts at most one of
// its distinct symbols. There are at most 16 increases per width.
func requiredSlots(data, order []int8) (slots [8]int) {
	var rank [256]byte
	for i, v := range order {
		rank[uint8(v)] = byte(i)
	}
	var encounters [256]int
	for off := 0; off < len(data); off += 16 {
		var group [16]byte
		n := 0
		for _, v := range data[off : off+16] {
			if encounters[uint8(v)] != off+1 {
				encounters[uint8(v)] = off + 1
				group[n] = rank[uint8(v)]
				n++
			}
		}
		for b := 4; b <= 7 && 1<<b < len(order); b++ {
			for slots[b] < n {
				cut := (1 << b) - slots[b]
				d := 0
				for _, v := range group[:n] {
					if int(v) >= cut {
						d++
					}
				}
				if d <= slots[b] {
					break
				}
				slots[b] = d
			}
		}
	}
	return slots
}
