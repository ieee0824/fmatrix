//go:build chainbench && !purego

package blockdot

func (q *Factors4) Mul4(dst []int32, b []int8, w []uint32) error {
	if q == nil || q.parts == nil || len(dst) != 4*q.m || len(b) != 4*q.k || len(w) < q.WorkLen4() {
		return ErrShape
	}
	if q.Classes() == 0 {
		clear(dst)
		return nil
	}
	table, tmp := q.split(w)
	if err := q.parts.Mul4(tmp, b, table); err != nil {
		return err
	}
	q.restore(dst, tmp)
	return nil
}
