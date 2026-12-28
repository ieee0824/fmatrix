//go:build !armprobe || (sproutprobe && (purego || !arm.6))

package indexpanel

import (
	"fmatrix/internal/arbor"
	"math/bits"
)

func (b *sproutBlock) sproutBuild(a []int8, n int, _ SproutMode, r *arbor.Recipe) bool {
	if !b.scalarTranspose(a, n, r) {
		return false
	}
	b.scalarMerge(r)
	return true
}

func (b *sproutBlock) sproutCount(last int) (n int) {
	for _, v := range b.mask[:last] {
		n += bits.OnesCount32(v)
	}
	return
}

func (b *sproutBlock) sproutEmit(dst []byte, n, last int, _ SproutMode) (int, int, bool) {
	return b.scalarEmit(dst, n, last)
}
