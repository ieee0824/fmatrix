//go:build arm.6 && !purego && (!armprobe || maskprobe)

package indexpanel

// tritMaskBuildARM reads 128 word-aligned signed 4-tuples from b and writes
// 32 groups of 16 subset sums at w (4096 bytes, 8-byte aligned). Each entry
// consists of (lane 0, lane 2) and (lane 1, lane 3), signed halfwords.
//
//go:noescape
func tritMaskBuildARM(w *uint32, b *int8)

// tritMaskBuildHalfARM uses only 64 rows of b and writes 2048 bytes. Its
// output is indexed locally from zero for either half of the input.
//
//go:noescape
func tritMaskBuildHalfARM(w *uint32, b *int8)

// tritMaskScanARM reads m > 0 rows of 32 bytes at a. Low and high nibbles
// are disjoint positive and negative masks. Both a and dst are word aligned.
// The three buffers are disjoint. No row-end padding is read.
//
//go:noescape
func tritMaskScanARM(dst *int32, a *byte, w *uint32, m int)

// tritMaskHalfARM builds two successive 2048-byte tables. It temporarily
// stores one packed four-lane sum per row in the last 8*m bytes of dst.
// All buffers are disjoint and word aligned, w additionally 8-byte aligned.
//
//go:noescape
func tritMaskHalfARM(dst *int32, a *byte, b *int8, w *uint32, m int)
