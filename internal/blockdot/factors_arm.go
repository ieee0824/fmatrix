//go:build arm.6 && armprobe && !purego

package blockdot

func (q *Factors4) Run(b []int8, w []uint32, dst []int32, fresh bool) bool {
	return q.RunWithGather(b, w, dst, fresh, false)
}

func (q *Factors4) RunWithGather(b []int8, w []uint32, dst []int32, fresh, fast bool) bool {
	if q == nil || q.parts == nil || len(dst) != 4*q.m || len(b) != 4*q.k || len(w) != q.WorkLen4() {
		return false
	}
	if q.Classes() == 0 {
		clear(dst)
		return true
	}
	table, tmp := q.split(w)
	if !q.parts.Run(b, table, tmp, fresh) {
		return false
	}
	if fast {
		q.restoreFast(dst, tmp)
	} else {
		q.restore(dst, tmp)
	}
	return true
}

func (q *Factors4) OctetCounts() (int, int, int, int) { return q.parts.OctetCounts() }
