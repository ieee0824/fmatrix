package fmatrix

import (
	"encoding/binary"
	"math"
	"slices"
)

// BatchLayout describes the two wire operands of an ARM1176 full-depth
// FP32 GEMM. All kernels traverse depth in ascending order.
type BatchLayout uint8

const (
	BatchPanels4 BatchLayout = iota + 1 // X in four-row panels, W in four-column panels
	BatchRows4                          // X row-major, W in four-column panels
	BatchRows8                          // X row-major, W in eight-column panels (as FP32x8)
)

// AppendPiBatch packs a row-major M×K left operand and a row-major K×N
// right operand. It returns the new slice, the size of the left operand in
// bytes and success. On failure it returns dst unchanged. K is divisible by
// four. Rows8 requires M even and N divisible by eight. The other layouts
// require M and N divisible by four. There is no padding or quantization.
func AppendPiBatch(dst []byte, a, b []float32, m, k, n int, layout BatchLayout) ([]byte, int, bool) {
	if min(m, k, n) < 1 || max(m, k, n) > 8192 || k%4 != 0 || !shape(a, m, k) || !shape(b, k, n) {
		return dst, 0, false
	}
	mr, nr := 4, 4
	switch layout {
	case BatchPanels4, BatchRows4:
	case BatchRows8:
		mr, nr = 2, 8
	default:
		return dst, 0, false
	}
	if m%mr != 0 || n%nr != 0 {
		return dst, 0, false
	}
	dst = slices.Grow(dst, 4*(len(a)+len(b)))
	if layout == BatchPanels4 {
		for i := 0; i < m; i += 4 {
			for l := range k {
				for r := range 4 {
					dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(a[(i+r)*k+l]))
				}
			}
		}
	} else {
		for _, v := range a {
			dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(v))
		}
	}
	for j := 0; j < n; j += nr {
		for l := range k {
			for _, v := range b[l*n+j : l*n+j+nr] {
				dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(v))
			}
		}
	}
	return dst, 4 * len(a), true
}
