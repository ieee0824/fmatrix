//go:build arm && armprobe && adjacentprobe

package main

import (
	"math"
	"unsafe"
)

func put(uint32)
func vfp()
func main() {}

const scaledUnit float32 = 0x1p104
const scaledBack float32 = 0x1p-104

func scaledFinite(v float32) bool {
	const edge = (1<<24 - 1) * scaledUnit
	return v >= -edge && v <= edge
}

type rowData struct {
	m, k, n int
	a       []int8
	b       [1][]int8
}
type overlapMasks struct {
	k, n   int
	a, b   []int8
	weight [4]int
}

func (m *overlapMasks) direct(_, row, col int) (x int) {
	for i := range m.k {
		x += int(m.a[row*m.k+i] * m.b[i*m.n+col])
	}
	return
}

var adjacentGuest struct {
	dst   [4 * 4 * 32]float32
	raw   [3 * 32]float32
	valid [32]int32
}

func run() {
	put(0x324d4953)
	vfp()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	offset := 4
	for range count {
		hdr := (*[3]uint32)(unsafe.Pointer(&data[offset]))
		k, h := int(hdr[0]), int(hdr[1])
		offset += 12
		const m = 4
		n := 4 * h
		if h < 1 || h > 32 || k < 1 || k > 1152 || offset+(m+n)*k > len(data) {
			return
		}
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), m*k)
		offset += m * k
		b := unsafe.Slice((*int8)(unsafe.Pointer(&data[offset])), n*k)
		offset = (offset + n*k + 3) &^ 3
		masks := overlapMasks{k: k, n: n, a: a, b: b}
		for i, x := range a {
			masks.weight[i/k] += int(x & 1)
		}
		g := &adjacentGuest
		v := adjacentChoice(k, hdr[2] != 0)
		p := adjacentPlan{v: v, h: h, half: m / 2, masks: &masks, good: g.valid[:h]}
		fallback := false
		for i := range m / 2 {
			if masks.weight[i] > v.xLimit() || masks.weight[i+m/2] >= v.d {
				fallback = true
			}
		}
		dst := g.dst[:n*m]
		var st adjacentStats
		if fallback {
			for i := range dst {
				dst[i] = float32(masks.direct(0, i/n, i%n))
			}
		} else {
			for row := range m / 2 {
				raw := g.raw[:3*h]
				for col := range raw {
					var z float32
					for i := range k {
						l := int(a[row*k+i]) + v.a*int(a[(row+m/2)*k+i])
						r := int(b[i*n+col]) + v.b*int(b[i*n+col+h])
						z += float32(l) * (scaledUnit * float32(r))
					}
					raw[col] = z
				}
				x, y := dst[row*n:][:n], dst[(row+m/2)*n:][:n]
				limit := v.d - masks.weight[row+m/2] - 1
				for i := range h {
					p.good[i] = 0
					if adjacentScalar(v, h, limit, i, x, y, raw) {
						p.good[i] = 1
					}
				}
				p.repair(0, row, x, y, raw, false, &st)
			}
		}
		for _, z := range dst {
			put(math.Float32bits(z))
		}
		if fallback {
			put(1)
		} else {
			put(0)
		}
		put(uint32(st.bad))
	}
	put(0x444e4521)
}
