//go:build arm.6 && armprobe && quadsprobe && tilesprobe && arborprobe && !purego

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

//go:noescape
func quadsPairARM(dst *int32, src *byte, table, bias *uint32, size int)

//go:noescape
func quadsPlainARM(dst *int32, src *byte, table, bias *uint32, size int)

//go:noescape
func quadsHideARM(dst *int32, src *byte, table, bias *uint32, size int)

//go:noescape
func quadsJumpARM(dst *int32, src *byte, table, bias *uint32, size int)

//go:noescape
func quadsPrimeARM(dst *int32, src *byte, table, bias *uint32, size int)

// Use the same call site for all scan variants.
var quadScans = [...]func(*int32, *byte, *uint32, *uint32, int){
	quadsPairARM, quadsPlainARM, quadsHideARM, quadsJumpARM, quadsPrimeARM, quadsJumpARM,
}

func (p *Quads) quadsNative(dst []int32, b []int8, w []uint32) bool {
	if uintptr(unsafe.Pointer(&w[0]))&7 != 0 || uintptr(unsafe.Pointer(&b[0]))&3 != 0 ||
		uintptr(unsafe.Pointer(&p.data[0]))&3 != 0 {
		return false
	}
	base, bias := &w[0], &w[0]
	if p.mode == QuadsTileJump {
		tilesTableARM(base, &b[0], &p.data[0], binary.LittleEndian.Uint32(p.data[16:]))
	} else {
		n := int(p.data[0]) * 2
		bias = &w[256+n]
		arborCenterARM(base, bias, &b[0], &p.data[1+n])
		if n != 0 {
			arborPairsARM(base, &w[256], &p.data[1], n/2)
		}
	}
	x := p.data[p.start:]
	quadScans[p.mode](&dst[0], &x[0], base, bias, len(x))
	return true
}
