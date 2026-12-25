//go:build chainbench && !purego

package blockdot

func (q *Factors4) Mul4(dst []int32, b []int8, w []uint32) error {
	return q.multiply(dst, b, w, false)
}

func (q *Factors4) MulFast4(dst []int32, b []int8, w []uint32) error {
	return q.multiply(dst, b, w, true)
}

func (q *Factors4) multiply(dst []int32, b []int8, w []uint32, fast bool) error {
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
	if fast {
		q.restoreFast(dst, tmp)
	} else {
		q.restore(dst, tmp)
	}
	return nil
}
