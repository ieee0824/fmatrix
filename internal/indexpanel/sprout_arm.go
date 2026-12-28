//go:build arm.6 && armprobe && sproutprobe && !purego

package indexpanel

import (
	"unsafe"

	"fmatrix/internal/arbor"
)

// Both readers require 4096 aligned bytes, even for a short block.
//
//go:noescape
func sproutFourARM(src *int8, mask *uint32, flip *byte) (bad uint32)

//go:noescape
func sproutWideARM(src *int8, mask *uint32, flip *byte) (bad uint32)

//go:noescape
func sproutMergeARM(mask *uint32, pairs *byte, count int)

//go:noescape
func sproutCountARM(mask *uint32, last int) (count int)

// All 32 cursors and every ID remain inside b. A negative head signals
// insufficient output space. Never call with an empty destination.
//
//go:noescape
func sproutEmitARM(b *sproutBlock, dst *byte, capacity, n, limit int) (head, trail int)

func (b *sproutBlock) sproutBuild(a []int8, n int, mode SproutMode, r *arbor.Recipe) bool {
	if mode == SproutScalar {
		if !b.scalarTranspose(a, n, r) {
			return false
		}
	} else {
		if n != 32 || uintptr(unsafe.Pointer(&a[0]))&3 != 0 {
			scratch := unsafe.Slice((*int8)(unsafe.Pointer(&b.row[0][0])), 4096)
			copy(scratch, a[:128*n])
			clear(scratch[128*n:])
			a = scratch
		}
		var bad uint32
		if mode == SproutSweep {
			bad = sproutWideARM(&a[0], &b.mask[0], &r[2])
		} else {
			bad = sproutFourARM(&a[0], &b.mask[0], &r[2])
		}
		if bad != 0 {
			return false
		}
		if n != 32 {
			live := uint32(1)<<n - 1
			for j := range 128 {
				b.mask[j] &= live
			}
		}
	}
	if mode <= SproutStripe {
		b.scalarMerge(r)
	} else if r.Count() != 0 {
		sproutMergeARM(&b.mask[0], &r[arbor.Header], r.Count())
	}
	return true
}

func (b *sproutBlock) sproutCount(last int) int {
	return sproutCountARM(&b.mask[0], last)
}

func (b *sproutBlock) sproutEmit(dst []byte, n, last int, mode SproutMode) (int, int, bool) {
	if mode <= SproutStripe || (len(dst) > 0 && uintptr(unsafe.Pointer(&dst[0]))&3 != 0) {
		return b.scalarEmit(dst, n, last)
	}
	if len(dst) == 0 {
		return 0, 0, false
	}
	limit := (last + 3) &^ 3
	clear(b.mask[last:limit])
	head, trail := sproutEmitARM(b, &dst[0], len(dst), n, limit)
	clear(b.cursor[:])
	return head, trail, head >= 0
}
