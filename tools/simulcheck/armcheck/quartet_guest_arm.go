//go:build arm && armprobe && quartetprobe

package main

import (
	"math"
	"unsafe"
)

func put(x uint32)
func vfp()
func main() {}

// One packed group of sixteen quartets. No allocation, OS, heap, or
// runtime startup. The table, primary packing and decoder are shared
// with the host. Read the original trits for the rare support path.
const maxQK, maxQN = 1152, 9

type rowData struct {
	m, k, n int
	a       []int8
	b       []int8
}
type overlapMasks struct {
	rowData
	weight  [64]int
	columns [1][maxQN]int
}

func (p *overlapMasks) common(_, row, col int) (count int) {
	for l := range p.k {
		count += int(p.a[row*p.k+l] & p.b[l*p.n+col] & 1)
	}
	return
}
func (p *overlapMasks) direct(_, row, col int) (x int) {
	for l := range p.k {
		x += int(p.a[row*p.k+l] * p.b[l*p.n+col])
	}
	return
}

var quadGuest struct {
	left    [16 * maxQK]float32
	input   [2 * maxQK]quadVector
	output  [2 * maxQN]quadVector
	product [16 * maxQN]float32
	dst     [64 * maxQN]float32
	codes   [(maxQK + 4) / 5 * maxQN]byte
	limit   [16]int
	peak    [4]int
}

func run() {
	put(0x324d4953)
	vfp()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	off := 4
	for range count {
		hdr := (*[3]uint32)(unsafe.Pointer(&data[off]))
		b, k, n := int(hdr[0]), int(hdr[1]), int(hdr[2])
		off += 12
		if k < 1 || k > maxQK || n < 1 || n > maxQN || off+(64+n)*k > len(data) {
			return
		}
		left := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), 64*k)
		off += 64 * k
		right := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), n*k)
		off = (off + n*k + 3) &^ 3
		masks := overlapMasks{rowData: rowData{64, k, n, left, right}}
		for i, x := range left {
			masks.weight[i/k] += int(x & 1)
		}
		for i, x := range right {
			masks.columns[0][i%n] += int(x & 1)
		}
		words := 4
		if b == quad129 || b == quad145 {
			words++
		}
		aux := quadAux{k: k, n: n, steps: (k + 4) / 5, words: words, input: quadGuest.input[:2*k], out: quadGuest.output[:2*n]}
		p := quartetPlan{b: b, h: 16, n: n, left: quadGuest.left[:16*k], product: quadGuest.product[:16*n],
			limit: quadGuest.limit[:], peak: quadGuest.peak[:], masks: &masks, table: &aux}
		p.pack(&masks.rowData)
		codes := quadGuest.codes[:aux.steps*n]
		fillQuadCodes(codes, right, k, n)
		for i := range p.h {
			for col := range n {
				var z float32
				for l := range k {
					z += p.left[i*k+l] * float32(right[l*n+col])
				}
				p.product[i*n+col] = z
			}
		}
		aux.mul(codes, false)
		var s quartetStats
		dst := quadGuest.dst[:64*n]
		p.decode(0, dst, &s)
		for _, x := range dst {
			put(math.Float32bits(x))
		}
		for _, x := range [...]int{s.rejects, s.fast, s.inspected, s.wide, s.common, s.dots, s.changed} {
			put(uint32(x))
		}
	}
	put(0x444e4521)
}
