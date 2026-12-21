package fmatrix

import (
	"encoding/binary"
	"math"
	"slices"
)

// SlabLayout selects how much of the input is reordered in advance. All
// other reordering is done on the Zero within the matrix product's timer.
type SlabLayout uint8

const (
	SlabPanels  SlabLayout = iota + 1 // X and W are both preordered
	SlabWeights                       // X stays row-major
	SlabRows                          // X and W both stay row-major
)

// AppendPiSlabs appends the operands X [m,k] and W [k,n] to dst in ARM
// application v35 reduction order. All dimensions and depth are positive
// multiples of four. Each mode fixes the slab depth and layout. A short
// final slab uses its exact depth. No padding, loss or scratch storage.
// On failure dst is unchanged. The second result counts bytes occupied by X.
func AppendPiSlabs(dst []byte, a, b []float32, m, k, n, depth int, layout SlabLayout) ([]byte, int, bool) {
	if min(m, k, n, depth) < 1 || max(m, k, n, depth) > 8192 || (m|k|n|depth)&3 != 0 || layout < SlabPanels || layout > SlabRows || !shape(a, m, k) || !shape(b, k, n) {
		return dst, 0, false
	}
	dst = slices.Grow(dst, 4*(len(a)+len(b)))
	put := func(v float32) { dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(v)) }
	if layout == SlabPanels {
		for p := 0; p < k; p += depth {
			for i := 0; i < m; i += 4 {
				for h := p; h < min(k, p+depth); h++ {
					for q := range 4 {
						put(a[(i+q)*k+h])
					}
				}
			}
		}
	} else {
		for _, v := range a {
			put(v)
		}
	}
	if layout == SlabRows {
		for _, v := range b {
			put(v)
		}
	} else {
		for p := 0; p < k; p += depth {
			for j := 0; j < n; j += 4 {
				for h := p; h < min(k, p+depth); h++ {
					for _, v := range b[h*n+j : h*n+j+4] {
						put(v)
					}
				}
			}
		}
	}
	return dst, len(a) * 4, true
}
