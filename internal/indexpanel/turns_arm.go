//go:build arm.6 && armprobe && turnsprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func turnTableARM(w *uint32, b *int8)

//go:noescape
func turnOrderARM(dst *int32, src *byte, w *uint32, m int)

//go:noescape
func turnFlipARM(dst *int32, src *byte, even, odd *uint32, m int)

func (p *Turns) nativeTurns(dst []int32, b []int8, w []uint32, even, odd int) bool {
	if p.core.k != 128 || uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 {
		return false
	}
	if p.mode == TurnOrder {
		turnTableARM(&w[0], &b[0])
		turnOrderARM(&dst[0], &p.core.data[0], &w[0], p.core.m)
	} else {
		lo, hi := &w[even*2], &w[odd*2]
		altTableARM(lo, hi, &b[0], 128, int(AltShared))
		turnFlipARM(&dst[0], &p.core.data[0], lo, hi, p.core.m)
	}
	return true
}
