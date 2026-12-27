//go:build arm.6 && armprobe && paintprobe && zerofastprobe && rows23probe && streams23probe && !purego

package indexpanel

import "unsafe"

//go:noescape
func rowFlagARM(dst *int32, b *int8, code *byte, groups int)

//go:noescape
func rowBranchARM(dst *int32, b *int8, code *byte, groups int)

//go:noescape
func rowSwapARM(dst *int32, b *int8, code *byte, groups int)

//go:noescape
func inlineFourARM(dst *int32, b *int8, code *byte, groups int)

//go:noescape
func byteFourARM(dst *int32, b *int8, code *byte, groups int)

func (p *Stream23Plan) stream23Native(dst []int32, b []int8) int {
	n := p.m / 4
	if n == 0 || (uintptr(unsafe.Pointer(&dst[0]))|uintptr(unsafe.Pointer(&b[0])))&3 != 0 {
		return 0
	}
	d, r, c := &dst[0], &b[0], &p.code[0]
	switch p.mode {
	case Stream23Flag:
		rowFlagARM(d, r, c, n)
	case Stream23Branch:
		rowBranchARM(d, r, c, n)
	case Stream23Swap:
		rowSwapARM(d, r, c, n)
	case Stream23Inline:
		inlineFourARM(d, r, c, n)
	case Stream23Byte:
		byteFourARM(d, r, c, n)
	default:
		return 0
	}
	return 4 * n
}
