//go:build arm.6 && armprobe && !purego && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import "unsafe"

//go:noescape
func reedScatterARM(b *sproutBlock, limit int)

func (b *sproutBlock) reedScatter(last int) {
	limit := (last + 3) &^ 3
	clear(b.mask[last:limit])
	reedScatterARM(b, limit)
}

//go:noescape
func reedEmitARM(b *sproutBlock, dst *byte, capacity, n, first int) (head, trail, raw int)

func (b *sproutBlock) reedEmitRange(dst []byte, first, n int) (int, int, int) {
	if n == 0 {
		return 0, 0, 0
	}
	if len(dst) == 0 {
		return reedShort, 0, 0
	}
	if uintptr(unsafe.Pointer(&dst[0]))&3 != 0 {
		return b.reedEmitRangeGo(dst, first, n)
	}
	return reedEmitARM(b, &dst[0], len(dst), n, first)
}
