//go:build arm.6 && armprobe && !purego

package blockdot

func (q *PartialDict4) Run(b []int8, w []uint32, dst []int32, fresh bool) bool {
	if q == nil || (q.local == nil && q.dictionary == nil) || len(dst) != 4*q.m || len(b) != 4*q.k || len(w) != q.WorkLen4() {
		return false
	}
	if q.dictionary == nil {
		if q.local.p.stride == 0 {
			clear(dst)
			return true
		}
		return q.local.Run(b, w, dst, fresh)
	}
	table, tmp := q.split(w)
	if !q.dictionary.Run(b, table, tmp, fresh) {
		return false
	}
	if q.local != nil && !q.local.Run(b, table, dst, false) {
		return false
	}
	q.restore(dst, tmp)
	return true
}
