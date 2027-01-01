//go:build arm && armprobe && !wordprobe

// Go/ARMv6 check under QEMU only. The fixed stack and UART come from
// armprobe's boot code. No heap, OS or Go package initialization.
package main

import (
	"math"
	"unsafe"
)

func put(x uint32)
func vfp()
func main() {}

var right [65536]float32
var tile [5 * 2047]float32

func run() {
	put(0x324d4953)
	vfp()
	tritTable, pairedTable = rowTables()
	// Only the private, generated input.bin layout is accepted here.
	data := (*[1 << 20]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	cases := *(*uint32)(unsafe.Pointer(&data[0]))
	if cases&(1<<31) != 0 {
		runWide(data, cases&^(1<<31))
		return
	}
	off := 4
	for i := uint32(0); i < cases; i++ {
		shape := (*[3]uint32)(unsafe.Pointer(&data[off]))
		m, k, n := int(shape[0]), int(shape[1]), int(shape[2])
		off += 12
		if m < 1 || m > 256 || k < 1 || k > 2047 || n < 1 || n > 256 || k*n > len(right) {
			return
		}
		h := (m + 1) / 2
		sz := 2 * ((h*k + 4) / 5)
		a := data[off : off+sz]
		off += sz
		sz = (k*n + 4) / 5
		readPlain(right[:k*n], data[off:off+sz])
		off = (off + sz + 3) &^ 3
		for row := 0; row < h; {
			// Use different panel boundaries to test offsets 0..4.
			block := min(1+(row/2)%5, h-row)
			readFiveAt(tile[:block*k], a, row*k)
			for u := range block {
				for j := range n {
					var z float32
					for t := range k {
						z += tile[u*k+t] * right[t*n+j]
					}
					const bias float32 = 1.5 * (1 << 35)
					q := float32(z+bias) - bias
					put(math.Float32bits(z - q))
					put(math.Float32bits(q * (1.0 / 4096)))
				}
			}
			row += block
		}
	}
	put(0x444e4521)
}
