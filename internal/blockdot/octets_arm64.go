//go:build chainbench && !purego

package blockdot

import (
	"unsafe"

	"golang.org/x/sys/cpu"
)

//go:noescape
func dotZipIndex16x4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipIndex12x4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipFrameFour(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipFrameEight(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipSplit12(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipBase8(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipPaired8(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipRaw8(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

//go:noescape
func dotZipWalk8(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

func (q *Octets4) Mul4(dst []int32, b []int8, w []uint32) error {
	if q == nil || q.p == nil || !cpu.ARM64.HasASIMDDP || len(b) != 4*q.p.k || len(dst) != 4*q.p.m || len(w) < q.WorkLen4() {
		return ErrShape
	}
	p := q.p
	if p.stride == 0 {
		clear(dst)
		return nil
	}
	zipRight4(b, w[:q.WorkLen4()])
	functions := [...]dotKernel{
		dotZipWords4, dotZipLong4, dotZipIndex16x4, dotZipIndex12x4, dotZipFrameFour, dotZipFrameEight,
		dotZipSplit12, dotZipBase8, dotZipBase8, dotZipPaired8, dotZipPaired8, dotZipRaw8, dotZipWalk8,
	}
	functions[q.mode](&w[0], &dst[0], &p.desc[0], unsafe.SliceData(p.sparse), unsafe.SliceData(p.dense),
		unsafe.SliceData(p.outside), p.m, len(p.desc)/p.m)
	return nil
}
