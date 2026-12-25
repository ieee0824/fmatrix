//go:build chainbench && !purego

package blockdot

import "unsafe"

func (q *PartialDict4) Mul4(dst []int32, b []int8, w []uint32) error {
	if q == nil || (q.local == nil && q.dictionary == nil) || len(dst) != 4*q.m || len(b) != 4*q.k || len(w) < q.WorkLen4() {
		return ErrShape
	}
	if q.dictionary == nil {
		return q.local.Mul4(dst, b, w)
	}
	table, tmp := q.split(w)
	if err := q.dictionary.Mul4(tmp, b, table); err != nil {
		return err
	}
	if q.local != nil {
		// Residual rows are sparse subsets in the same packed format.
		// The dictionary already generated this right table.
		p := q.local.p
		dotZipPaired8(&table[0], &dst[0], &p.desc[0], unsafe.SliceData(p.sparse), nil, nil, p.m, len(p.desc)/p.m)
	}
	q.restore(dst, tmp)
	return nil
}
