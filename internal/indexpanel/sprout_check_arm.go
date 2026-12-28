//go:build arm.6 && armprobe && sproutprobe && !zeroprobe && !purego

package indexpanel

import (
	"fmatrix/internal/arbor"
	"unsafe"
)

var sproutChecked bool

// Exercise the native code before the timed regions. Check the exact
// masks, not only the reconstructed products. Each of the 4096 input
// positions is set once, with a different column for each row.
func CheckSproutARM() bool {
	if sproutChecked {
		return true
	}
	var guard struct {
		low  uint32
		s    sproutBlock
		high uint32
	}
	if unsafe.Sizeof(guard.s) != 5248 || unsafe.Offsetof(guard.s.row) != 1152 || unsafe.Offsetof(guard.s.cursor) != 1024 {
		return false
	}
	guard.low, guard.high = 0xabcdef01, 0x98765432
	s := &guard.s
	storage := make([]int8, 4096+4)
	a := storage[:4096]
	var r arbor.Recipe
	for j := range 16 {
		r[2+j] = byte(j*93 + 5)
	}
	for offset := range 128 {
		for i := range 32 {
			a[128*i+((offset+i)&127)] = 1
		}
		for _, mode := range [2]SproutMode{SproutBlock, SproutSweep} {
			if !s.sproutBuild(a, 32, mode, &r) {
				return false
			}
			n := 0
			for j := range 128 {
				want := uint32(1) << ((j - offset) & 127)
				if r.Flipped(j) {
					want = ^want
				}
				if s.mask[j] != want {
					return false
				}
				v := want
				for v != 0 {
					v &= v - 1
					n++
				}
			}
			if s.sproutCount(128) != n {
				return false
			}
		}
		for i := range 32 {
			a[128*i+((offset+i)&127)] = 0
		}
	}
	for _, i := range [...]int{0, 1, 2, 3, 13, 31, 126, 127, 4095} {
		for _, x := range [...]int8{-128, -1, 2, 64, 127} {
			a[i] = x
			if s.sproutBuild(a, 32, SproutBlock, &r) || s.sproutBuild(a, 32, SproutSweep, &r) {
				return false
			}
			a[i] = 0
		}
	}
	for i := range storage {
		storage[i] = int8(((i * 93) ^ (i >> 6)) >> 3 & 1)
	}
	r[0] = 127
	r[18], r[19] = 0, 1
	for i := 1; i < 127; i++ {
		r[18+2*i], r[19+2*i] = byte(i+1), byte(127+i)
	}
	var ref sproutBlock
	for n := 1; n <= 32; n++ {
		input := storage[n&3:][:128*n]
		if !ref.sproutBuild(input, n, SproutScalar, &r) {
			return false
		}
		for _, mode := range [2]SproutMode{SproutBlock, SproutSweep} {
			if !s.sproutBuild(input, n, mode, &r) {
				return false
			}
			for j := range 255 {
				if s.mask[j] != ref.mask[j] {
					return false
				}
			}
		}
	}
	// Full and empty rows, all suffixes, exact, oversized, too small
	// and out-of-range reservations. The all-ones recipe mismatch also
	// forces the unhinted one-pass packer through its retry.
	const m = 131
	rows := make([]int8, 128*m)
	for i := range m {
		for j := range min(128, i) {
			rows[128*i+j] = 1
		}
	}
	for trial := range 3 {
		if trial == 1 {
			r = arbor.Recipe{}
		}
		if trial == 2 {
			for i := range rows {
				rows[i] = 1
			}
		}
		refPlan, e := PackQuads(rows, m, 128, QuadsJump, &r)
		if e != nil {
			return false
		}
		h := refPlan.Bytes() - refPlan.start - m
		for mode := SproutScalar; mode <= SproutSized; mode++ {
			for _, hint := range [...]int{h, 0, h - 1, h + 1, -1, 128*m + 1} {
				p, err := PackSprout(rows, m, 128, mode, &r, hint)
				if err != nil || p.start != refPlan.start || p.Bytes() != refPlan.Bytes() {
					return false
				}
				for j, v := range p.data {
					if v != refPlan.data[j] {
						return false
					}
				}
				if mode != SproutSized {
					break
				}
			}
		}
	}
	for j := range 128 {
		s.mask[j] = ^uint32(0)
	}
	buf := make([]byte, 129*32+8)
	for _, capacity := range [...]int{0, 1, 127, 128, 129, 130, 257, 258, 129*32 - 1, 129 * 32} {
		for j := range buf {
			buf[j] = 0xc7
		}
		head, trail, ok := s.sproutEmit(buf[4:4+capacity], 32, 128, SproutBlock)
		if ok != (capacity == 129*32) || ok && (head != 4096 || trail != 32) {
			return false
		}
		for j, v := range buf {
			if (j < 4 || j >= 4+capacity) && v != 0xc7 {
				return false
			}
		}
	}
	if guard.low != 0xabcdef01 || guard.high != 0x98765432 {
		return false
	}
	sproutChecked = true
	return true
}
