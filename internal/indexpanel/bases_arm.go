//go:build arm.6 && armprobe && cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe && hingeprobe && basesprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func basesAddARM(tmp *uint32, a, b uint32)

//go:noescape
func basesBuildARM(dst *uint32, keys *byte, tmp *uint32, n, stride int)

//go:noescape
func basesSignedARM(dst *int32, rows *byte, start *uint32, m, pitch, offset int)

//go:noescape
func basesLanesARM(dst *int32, rows *byte, start *uint32, m, width int)

func (p *BasesPlan) nativeBases(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&p.data[basesHead]))&3 != 0 {
		return false
	}
	tmp, table := w[:128], w[128:]
	var carry uint64
	at := len(p.data)
	mode := BasesMode(p.data[0])
	for j := 7; j >= 0; j-- {
		pos := 8 + 2*j
		g, q := int(p.data[pos]), int(p.data[pos+1])+1
		at -= 2 * q
		twinAllARM(&tmp[0], &b[64*g], 4, 4)
		if mode == BasesOffset && j != 1 {
			bias := basesBias(tmp, p.data[at:at+2*q], j, &carry)
			basesAddARM(&tmp[0], uint32(bias), uint32(bias>>32))
		}
		start, stride := p.layout(j, q)
		basesBuildARM(&table[2*start], &p.data[at], &tmp[0], q, 8*stride)
	}
	if mode >= BasesLane256 {
		basesLanesARM(&dst[0], &p.data[basesHead], &table[0], p.m, p.Pitch()/2)
	} else {
		basesSignedARM(&dst[0], &p.data[basesHead], &table[2*int(p.data[1])], p.m, p.Pitch()*8, int(mode))
	}
	return true
}
