//go:build !purego && ((arm && arm.6 && armprobe) || (arm64 && chainbench))

package blockdot

import "unsafe"

//go:noescape
func gatherClasses4(dst, partial *int32, ids *uint16, ends *uint32, m, degree int)

func (q *Factors4) restoreFast(dst, partial []int32) {
	gatherClasses4(&dst[0], &partial[0], &q.ids[0], unsafe.SliceData(q.ends), q.m, q.degree)
}
