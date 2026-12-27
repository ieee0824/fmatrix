//go:build arm.6 && armprobe && paintprobe && zerofastprobe && !purego

package indexpanel

import "unsafe"

//go:noescape
func pickZero24ARM(dst *int32, b *int8, code *byte, groups int)

//go:noescape
func pickZero16ARM(dst *int32, b *int8, code *byte, right, color *int8, groups int)

func (p *PickPlan) pickZeroRows(dst []int32, b []int8) int {
	// All code and data loads are word-aligned. LDM and STM on the
	// ARM1176 require this even when unaligned single loads are enabled.
	if (uintptr(unsafe.Pointer(&dst[0]))|uintptr(unsafe.Pointer(&b[0]))|
		uintptr(unsafe.Pointer(&p.code[0])))&3 != 0 {
		return 0
	}
	if p.left == 0 {
		groups := p.m / 4
		if groups != 0 {
			pickZero24ARM(&dst[0], &b[0], &p.code[0], groups)
		}
		return 4 * groups
	}
	if p.lbits != 6 || p.rbits != 6 || p.m < 2 {
		return 0
	}
	// The one-based color index uses the last right column as its
	// base. A zero color is never loaded, even if there are no colors.
	groups := p.m / 2
	pickZero16ARM(&dst[0], &b[0], &p.code[0], &b[4*p.left],
		&b[4*(p.left+p.right-1)], groups)
	return 2 * groups
}
