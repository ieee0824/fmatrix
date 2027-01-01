//go:build arm && armprobe && chainprobe

package main

import (
	"math"
	"unsafe"
)

func put(x uint32)
func vfp()
func main() {}

type rowData struct {
	m, k, n int
	a       []int8
	b       [1][]int8
}

var chainProbe struct {
	left   [(chainTile + chainChecks) * 1024]float32
	prod   [(chainTile + chainChecks) * 13]float32
	dst    [3 * chainTile * 13]float32
	weight [3 * chainTile]int
}

func run() {
	put(0x324d4953)
	vfp()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	off := 4
	const h, m = chainTile, 3 * chainTile
	for range count {
		header := (*[2]uint32)(unsafe.Pointer(&data[off]))
		k, n := int(header[0]), int(header[1])
		off += 8
		if k < 1 || k > 1024 || n < 1 || n > 13 || off+m*k+k*n > len(data) {
			return
		}
		r := rowData{m: m, k: k, n: n}
		r.a = unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), m*k)
		off += m * k
		r.b[0] = unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), k*n)
		off = (off + k*n + 3) &^ 3
		p := chainRows{h: h, left: chainProbe.left[:(h+chainChecks)*k], weight: chainProbe.weight[:]}
		p.pack(&r)
		dst := chainProbe.dst[:m*n]
		for i := range h + chainChecks {
			for c := range n {
				var sum float32
				for l, v := range p.left[i*k:][:k] {
					sum += v * float32(r.b[0][l*n+c])
				}
				chainProbe.prod[i*n+c] = sum
			}
		}
		var stats chainStats
		for c := range n {
			z := chainColumn{p: &p, r: &r, dst: dst, stats: &stats, col: c}
			var inner [chainChecks]int
			for i := range h {
				b := chainBase(i)
				v := int(chainProbe.prod[i*n+c])
				x := centeredOdd(v, b)
				q := (v - x) / b
				y := centeredOdd(q, b)
				high := (q - y) / b
				dst[i*n+c] = float32(x)
				dst[(i+h)*n+c] = float32(y)
				dst[(i+2*h)*n+c] = float32(high)
				if i < chainInner {
					inner[i/3] += chainLinear(i%3, x, y, high)
				}
			}
			var d [2][chainLen]int
			active := false
			for side := range 2 {
				prev := 0
				for j, row := range p.coeff {
					current := inner[side*chainLen+j]
					value := int(chainProbe.prod[(h+side*chainLen+j)*n+c]) - 29*current + prev
					for i, w := range row {
						value -= w * z.digit(chainInner+i, 2-side)
					}
					d[side][j] = value
					if value != 0 {
						active = true
					}
					prev = current
				}
			}
			if active {
				z.repair(&d)
			}
		}
		for _, v := range dst {
			put(math.Float32bits(v))
		}
		put(uint32(stats.changed))
	}
	put(0x444e4521)
}
