package blockdot

import "fmatrix/colpair"

// PackFork chooses at most one replacement in a single-segment table.
// It returns the change relative to PackShared with the same order.
func PackFork(src []int8, m, k int, order colpair.Order, cost colpair.Cost) (*Shared, colpair.Fork, error) {
	if !validShared(src, m, k) || k > 2*pairEntries {
		return nil, colpair.Fork{}, ErrShape
	}
	p, f, err := colpair.ForkDense(src, m, k, order, cost)
	if err != nil {
		return nil, colpair.Fork{}, ErrShape
	}
	if f.Slot < 0 {
		return packSharedPlan(src, m, k, p), f, nil
	}
	// Keep both special words at the end. Every earlier word can pass
	// through the ordinary four-pair ARM emitter unchanged.
	a := &Shared{m: m, k: k, pairs: p.Pairs, ends: make([]uint32, m), items: make([]uint32, int(p.Records-f.Saved))}
	t := len(a.pairs) - 2
	a.pairs[f.Slot] = a.pairs[t]
	a.pairs[t] = colpair.Pair{First: f.First, Second: f.Center}
	a.pairs[t+1] = colpair.Pair{First: f.Last, Second: f.Center}
	n := 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		n += emitShared(a.items[n:], row, a.pairs[:t], rawPairShift)
		x, y := uint32(uint8(row[f.First])), uint32(uint8(row[f.Last]))
		w := uint32(uint8(row[f.Center])) << 8
		if x != 0 || y == 0 {
			x |= w
		} else {
			y |= w
		}
		if x != 0 {
			a.items[n] = uint32(t)<<18 | x
			n++
		}
		if y != 0 {
			a.items[n] = uint32(t+1)<<18 | y
			n++
		}
		a.ends[i] = uint32(n)
	}
	if n != len(a.items) {
		panic("blockdot: inconsistent fork count")
	}
	return a, f, nil
}
