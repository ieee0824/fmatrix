package factorgrid

import "unsafe"

// NewLazyMemoWorker is NewLazyWorker with a bounded table for signed
// binary expressions that become equal within a single RHS column.
// At most min(entries, number of static pairs) entries are allocated.
// Zero entries disables the table. Collisions replace only the index
// into the immutable values of this column, never the values themselves.
func (p *MergeFlow) NewLazyMemoWorker(entries int) (*MergeLazyFlowWorker, error) {
	if p == nil || p.m <= 0 || entries < 0 || entries > twoSideLimit {
		return nil, ErrShape
	}
	w := p.NewLazyWorker()
	if n := min(entries, len(p.pairs)); n > 0 {
		w.cache = &lazyFlowTable{slots: make([]lazyFlowEntry, n)}
	}
	return w, nil
}

type lazyFlowTable struct {
	slots []lazyFlowEntry
	head  int32
}

type lazyFlowEntry struct {
	a, b, id, next int32
}

func (t *lazyFlowTable) retainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*t)) + uint64(unsafe.Sizeof(lazyFlowEntry{}))*uint64(cap(t.slots))
}

// Normalize the key up to sign and operand order. Leave the choice
// of the first operand for actual arithmetic to the calling worker.
// id always denotes a new physical value if the lookup misses.
func (t *lazyFlowTable) findOrInsert(a, b, id int32) int32 {
	if flowAbs(a) > flowAbs(b) {
		a, b = b, a
	}
	invert := a < 0
	if invert {
		a, b, id = -a, -b, -id
	}
	h := uint32(a)*0x9e3779b1 ^ uint32(b)*0x85ebca6b
	idx := int32((uint64(h) * uint64(len(t.slots))) >> 32)
	e := &t.slots[idx]
	if e.a == a && e.b == b {
		if invert {
			return -e.id
		}
		return e.id
	}
	if e.id == 0 {
		e.next = t.head
		t.head = idx + 1
	}
	e.a, e.b, e.id = a, b, id
	return 0
}

func (t *lazyFlowTable) reset() {
	for t.head != 0 {
		e := &t.slots[t.head-1]
		t.head = e.next
		*e = lazyFlowEntry{}
	}
}
