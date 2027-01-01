//go:build arm && armprobe && !wordprobe

package main

import (
	"math"
	"unsafe"
)

// Each fixture supplies one group of two or three rows and the right
// matrix as plain five-trit bytes. Construct the two- or three-digit
// coefficients on this CPU. There are no expected answers in the guest.
func runWide(data []byte, count uint32) {
	off := 4
	for range count {
		shape := (*[4]uint32)(unsafe.Pointer(&data[off]))
		m, k, n, base := int(shape[0]), int(shape[1]), int(shape[2]), int(shape[3])
		off += 16
		if (m != 2 && m != 3) || k < 1 || k > 2895 || n < 1 || n > 256 || k*n > len(right) || m*k > len(tile) {
			return
		}
		sz := (m*k + 4) / 5
		readPlain(tile[:m*k], data[off:off+sz])
		off += sz
		sz = (k*n + 4) / 5
		readPlain(right[:k*n], data[off:off+sz])
		off = (off + sz + 3) &^ 3
		b := float32(base)
		for j := range k {
			v := tile[k+j]
			if m == 3 {
				v += b * tile[2*k+j]
			}
			tile[j] += b * v
		}
		one := float32(1) / b
		two := float32(1) / (b * b)
		const bias = float32(1.5 * (1 << 23))
		for j := range n {
			var z float32
			for i := range k {
				z += tile[i] * right[i*n+j]
			}
			q := float32(float32(z*one)+bias) - bias
			put(math.Float32bits(z - b*q))
			if m == 3 {
				h := float32(float32(z*two)+bias) - bias
				put(math.Float32bits(q - b*h))
				q = h
			}
			put(math.Float32bits(q))
		}
	}
	put(0x444e4521)
}
