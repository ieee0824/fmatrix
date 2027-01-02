//go:build arm && armprobe && prefixprobe

package main

import (
	"math"
	"unsafe"
)

func put(uint32)
func vfp()
func main() {}

func scaledFinite(v float32) bool {
	const edge = (1<<24 - 1) * scaledUnit
	return v >= -edge && v <= edge
}

var prefixGuest struct {
	dst                  [20]float32
	left                 [prefixMax]float32
	right                [2 * prefixMax]byte
	steps                [64]prefixStep
	rules                [prefixMax + 1]prefixRule
	table                [243][2]float32
	repairTable          roomRepair
	over, accept, repair bool
}

func guestPrefix(out []float32, a, b []int8, m, k, n, mode int) {
	h := n / 5
	g := &prefixGuest
	mixed := mode >= 2
	cuts := prefixSchedule(a, m, k, mode == 1, mixed, mode == 3, g.rules[:], g.steps[:0])
	g.repairTable.init(min(k, 3072))
	g.table = prefixTable(mixed)
	for l := range k {
		for i := range h {
			u := b[l*n+i:]
			g.right[l*h+i] = tritCode(u[0], u[h], u[2*h], u[3*h], u[4*h])
		}
	}
	for row := range m {
		for l := range k {
			g.left[l] = float32(a[row*k+l])
		}
		for col := range h {
			s := prefixState{prefixOffset, 0}
			for _, part := range cuts {
				var p, r float32
				for l := part.begin; l < part.end; l++ {
					v := g.table[g.right[l*h+col]]
					p += g.left[l] * v[0]
					r += g.left[l] * v[1]
				}
				z, ok := twistRead(p, r)
				if !ok {
					g.over = true
				}
				s = s.update(z, ok, part.rule)
			}
			x, ok := s.decode(mixed)
			if !ok {
				g.repair = true
				y := prefixRepair(&g.repairTable, g.left[:k], g.right[:k*h], h, col)
				for d := range x {
					x[d] = int32(y[d])
				}
			} else {
				g.accept = true
			}
			for d, v := range x {
				out[row*n+d*h+col] = float32(v)
			}
		}
	}
}

func run() {
	put(0x324d4953)
	vfp()
	tritTable, pairedTable = rowTables()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	offset := 4
	for range count {
		hdr := (*[8]uint32)(unsafe.Pointer(&data[offset]))
		offset += 32
		mode, m, k, n := int(hdr[0]), int(hdr[1]), int(hdr[2]), int(hdr[3])
		if m < 1 || m > 2 || k < 1 || k > prefixMax || n < 5 || n > 10 || n%5 != 0 || mode > 3 || offset+(m+n)*k > len(data) {
			return
		}
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), m*k)
		offset += m * k
		b := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), n*k)
		offset = (offset + n*k + 3) &^ 3
		dst := prefixGuest.dst[:m*n]
		for i := range dst {
			dst[i] = 99999
		}
		prefixGuest.over, prefixGuest.accept, prefixGuest.repair = false, false, false
		guestPrefix(dst, a, b, m, k, n, mode)
		if hdr[5] != 0 && !prefixGuest.over || hdr[6] != 0 && !prefixGuest.accept || hdr[7] != 0 && !prefixGuest.repair {
			put(0xbad)
			return
		}
		for _, v := range dst {
			put(math.Float32bits(v))
		}
	}
	put(0x444e4521)
}
