//go:build !arm64 || purego

package residual

import "unsafe"

// Comparing fixed-size arrays of words lets the Go compiler use its
// optimized equality routine. Every read is entirely within both slices.
func (s *side) diffBlocks(x, y []float32, start int, limit int64) (int, bool) {
	const block = 32
	j := 0
	for ; j <= len(x)-block; j += block {
		a := (*[block]uint32)(unsafe.Pointer(&x[j]))
		b := (*[block]uint32)(unsafe.Pointer(&y[j]))
		if *a == *b {
			continue
		}
		for u := range block {
			if a[u] != b[u] && !s.change(j+u+start, x[j+u], y[j+u], limit) {
				return j, false
			}
		}
	}
	return j, true
}

func vectorShift(dst, src []float32, x float32) int        { return 0 }
func vectorUpdate(dst, base, src []float32, x float32) int { return 0 }

func vectorInterval(dst, base []float32, rank []uint32, lo, width uint32, inside, outside float32) int {
	return 0
}
