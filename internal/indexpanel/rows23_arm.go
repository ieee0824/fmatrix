//go:build arm.6 && armprobe && paintprobe && zerofastprobe && rows23probe && !purego

package indexpanel

import "unsafe"

//go:noescape
func ellTwoARM(dst *int32, b *int8, code *byte, groups int)

//go:noescape
func ellThreeARM(dst *int32, b *int8, code *byte, groups int)

//go:noescape
func pred24ARM(dst *int32, b *int8, code *byte, groups int)

//go:noescape
func block23ARM(dst *int32, b *int8, code *byte, groups int)

//go:noescape
func split23ARM(dst *int32, b *int8, code *byte, groups int)

//go:noescape
func orbit19ARM(dst *int32, b *int8, code *byte, groups int)

func (p *Rows23Plan) rows23Native(dst []int32, b []int8) int {
	size := 4
	if p.mode == Rows23Orbit {
		size = 5
	}
	n := p.m / size
	if n == 0 || (uintptr(unsafe.Pointer(&dst[0]))|uintptr(unsafe.Pointer(&b[0]))|uintptr(unsafe.Pointer(&p.code[0])))&3 != 0 {
		return 0
	}
	d, r, c := &dst[0], &b[0], &p.code[0]
	switch p.mode {
	case Rows23ELL:
		if p.width == 2 {
			ellTwoARM(d, r, c, n)
		} else {
			ellThreeARM(d, r, c, n)
		}
	case Rows23Raw:
		pickZero24ARM(d, r, c, n)
	case Rows23Pred:
		pred24ARM(d, r, c, n)
	case Rows23Block:
		block23ARM(d, r, c, n)
	case Rows23Split:
		split23ARM(d, r, c, n)
	case Rows23Orbit:
		orbit19ARM(d, r, c, n)
	}
	return n * size
}
