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
	if l == nil || l.m == 0 {
		return nil, ErrShape
	}
	if bits != 0 && (bits < 4 || bits > 7) {
		return nil, ErrIndexBits
	}
	cnt := blockCounts(l.data)
	order := cnt.order()
	t := len(l.data)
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
			for _, v := range order[q.direct:] {
				q.literals += cnt[uint8(v)]
			}
		}
		// One register of the ordinary table is replaced by a
		// moving window. Its 16-byte guard costs exactly that much.
		c := int64(t/8)*int64(b) + int64(width) + int64(q.literals)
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
		return 16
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
	pos := 0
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
	if pos != q.literals {
		panic("lowbit: inconsistent block counts")
	}
	return p
}

func (d *indexCursor) lookupBlocks(block []int8) {
	k := len(d.table)
	for len(block) > 0 {
		group := block[:16]
		n := 0
		for i, x := range group {
			id := int(x)
			if id < k {
				group[i] = d.table[id]
			} else {
				group[i] = d.literal[id-k]
				n = max(n, id-k+1)
			}
		}
		d.literal = d.literal[n:]
		block = block[16:]
	}
}
