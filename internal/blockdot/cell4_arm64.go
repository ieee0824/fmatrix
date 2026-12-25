//go:build !purego

package blockdot

import (
	"unsafe"

	"golang.org/x/sys/cpu"
)

//go:noescape
func dotZipLong4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

func (a *Cell4) ordered(dst []int32, b []int8, w []uint32) error {
	p := a.p
	if !cpu.ARM64.HasASIMDDP {
		a.order.right16(b, w, 0)
		return p.Mul4(dst, w)
	}
	a.order.right(b, w)
	dotZipLong4(&w[0], &dst[0], &p.desc[0], unsafe.SliceData(p.sparse), unsafe.SliceData(p.dense),
		unsafe.SliceData(p.outside), p.m, len(p.desc)/p.m)
	return nil
}
