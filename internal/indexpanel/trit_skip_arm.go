//go:build arm.6 && !purego && (!armprobe || maskprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "unsafe"

// All readers consume streams produced by packTritSkip. The stream and
// destination are word aligned and the subset table is doubleword aligned.
// A sparse marker is followed by one byte of two nibble skips per bank.
//
//go:noescape
func tritSkipScanARM(dst *int32, a *byte, w *uint32, m int)

// tritSkipFirstARM writes two packed words per row into dst[2*m:] and
// returns the number of bytes consumed before the second sweep.
//
//go:noescape
func tritSkipFirstARM(dst *int32, a *byte, w *uint32, m int) (used int)

//go:noescape
func tritSkipLastARM(dst *int32, a *byte, w *uint32, m int)

func (p *TritSkip) nativeSkip(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 ||
		uintptr(unsafe.Pointer(&b[0]))&3 != 0 || uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		return false
	}
	if p.half {
		if uintptr(unsafe.Pointer(&dst[0]))&7 != 0 {
			return false
		}
		tritMaskBuildHalfARM(&w[0], &b[0])
		n := tritSkipFirstARM(&dst[0], &p.data[0], &w[0], p.m)
		tritMaskBuildHalfARM(&w[0], &b[256])
		tritSkipLastARM(&dst[0], &p.data[n], &w[0], p.m)
		return true
	}
	tritMaskBuildARM(&w[0], &b[0])
	tritSkipScanARM(&dst[0], &p.data[0], &w[0], p.m)
	return true
}
