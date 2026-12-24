//go:build !purego

package blockdot

import (
	"unsafe"

	"golang.org/x/sys/cpu"
)

//go:noescape
func dotCoverRows4(b *uint32, dst *int32, desc *uint32, row *int8, extras *uint32, m, segments int)

func (p *Patch4) dotCover4(dst []int32, b []int8, buf []uint32) bool {
	if !cpu.ARM64.HasASIMDDP {
		return false
	}
	naturalRight4(b, buf, false)
	dotCoverRows4(&buf[0], &dst[0], &p.desc[0], &p.dense[0], unsafe.SliceData(p.outside), p.m, len(p.desc)/p.m)
	return true
}
