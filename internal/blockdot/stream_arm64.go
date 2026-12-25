//go:build !purego

package blockdot

import (
	"unsafe"

	"golang.org/x/sys/cpu"
)

//go:noescape
func dotStream4(b *uint32, dst *int32, desc, items *uint32, row *int8, extras *uint32, m, segments int)

// All natural cuts start on an even slot. Permuted columns may start
// on an odd slot and are always paired with the wider portable table.
func (a *Slice4) stream(dst []int32, buf, extras []uint32) bool {
	if !cpu.ARM64.HasASIMDDP || len(a.pairs) != 0 {
		return false
	}
	dotStream4(&buf[0], &dst[0], &a.desc[0], unsafe.SliceData(a.sparse),
		unsafe.SliceData(a.dense), unsafe.SliceData(extras), a.m, len(a.desc)/a.m)
	return true
}

//go:noescape
func dotCSRRows4(b *int8, dst *int32, items, ends *uint32, m int)

func streamRaw(dst []int32, b []int8, items, ends []uint32, direct bool) bool {
	if direct || !cpu.ARM64.HasASIMDDP {
		return false
	}
	dotCSRRows4(&b[0], &dst[0], &items[0], &ends[0], len(ends))
	return true
}
