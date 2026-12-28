//go:build arm.6 && armprobe && !zeroprobe && !purego && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe

package indexpanel

import (
	"bytes"
	"unsafe"

	"fmatrix/internal/arbor"
)

var reedChecked bool

// CheckReedARM exercises the scatter and encoder outside timing. Check
// final counts independently of the order used by the old Sprout emitter.
func CheckReedARM() bool {
	if reedChecked {
		return true
	}
	var guard struct {
		l uint32
		b sproutBlock
		h uint32
	}
	guard.l, guard.h = 0x12345678, 0x98765432
	b := &guard.b
	var ref sproutBlock
	if unsafe.Sizeof(*b) != 5248 || unsafe.Offsetof(b.cursor) != 1024 || unsafe.Offsetof(b.row) != 1152 {
		return false
	}
	for d := 0; d < 128; d++ {
		for i := range b.mask {
			b.mask[i] = ^uint32(0)
		}
		for j := 0; j < 128+d; j++ {
			b.mask[j] = 1<<((j+d)&31) | 1<<((j*3+1)&31)
		}
		ref.mask = b.mask
		b.reedScatter(128 + d)
		ref.reedScatterGo(128 + d)
		if b.cursor != ref.cursor {
			return false
		}
		for i, n := range b.cursor {
			if !bytes.Equal(b.row[i][:n], ref.row[i][:n]) {
				return false
			}
		}
	}
	for j := range 128 {
		b.mask[j] = ^uint32(0)
	}
	b.reedScatter(128)
	for i, n := range b.cursor {
		if n != 128 || b.row[i][0] != 0 || b.row[i][127] != 127 {
			return false
		}
	}
	x, y := make([]byte, 32*129+8), make([]byte, 32*129+8)
	for w := 0; w <= 128; w++ {
		for i := range 32 {
			b.cursor[i] = uint32(w)
			for j := range 128 {
				b.row[i][j] = byte(j + i)
				if i >= 4 && j < w {
					b.row[i][j] = byte(j + 4)
				}
			}
		}
		for _, n := range [...]int{1, 2, 3, 4, 5, 32} {
			first := 0
			if n == 5 {
				first = 27
			}
			h0, t0, r0 := b.reedEmitRangeGo(y, first, n)
			last := b.mask[255]
			exact := h0 + t0
			for _, size := range [...]int{0, max(0, exact-1), max(0, exact), 32 * 129} {
				for i := range 4 {
					x[i], x[4+size+i] = 0xa5, 0x5a
				}
				dst := x[4 : 4+size]
				b.mask[255] = 0
				h, t, r := b.reedEmitRange(dst, first, n)
				if h0 == reedLong {
					if h != reedLong && !(size == 0 && h == reedShort) {
						return false
					}
				} else if size < exact {
					if h != reedShort {
						return false
					}
				} else if h != h0 || t != t0 || r != r0 || b.mask[255] != last ||
					!bytes.Equal(dst[:h], y[:h]) || !bytes.Equal(dst[size-t:], y[len(y)-t:]) {
					return false
				}
				for i := range 4 {
					if x[i] != 0xa5 || x[4+size+i] != 0x5a {
						return false
					}
				}
			}
		}
	}
	if guard.l != 0x12345678 || guard.h != 0x98765432 {
		return false
	}
	var r arbor.Recipe
	a := make([]int8, 128*33)
	for j := range 128 {
		a[32*128+j] = 1
	}
	p, err := PackReed(a, 33, 128, &r, 128)
	if err != nil || p.signed || p.Bytes() != 20+33+128 {
		return false
	}
	reedChecked = true
	return true
}
