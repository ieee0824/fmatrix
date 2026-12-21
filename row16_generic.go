//go:build !arm64 || purego

package fmatrix

import (
	"encoding/binary"
	"math"
)

func copyCoefficients(dst []float32, src []byte) {
	for i := range dst {
		dst[i] = math.Float32frombits(binary.LittleEndian.Uint32(src[4*i:]))
	}
}
func reduceRows(c, table []float32, refs []byte, m, n, width, groups int) int { return 0 }

func reduceByteRows(c, table []float32, refs []byte, m, n, width, groups int) int { return 0 }
