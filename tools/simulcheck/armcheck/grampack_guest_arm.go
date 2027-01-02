//go:build arm && armprobe && (sidonprobe || sixsumprobe)

package main

import (
	"math"
	"math/bits"
	"unsafe"
)

func put(uint32)
func vfp()
func main() {}

func scaledFinite(v float32) bool {
	const edge = (1<<24 - 1) * scaledUnit
	return -edge <= v && v <= edge
}

type rowData struct {
	k, n int
	b    [1][]int8
}
type overlapMasks struct {
	words   int
	a       []geoMask
	b       [1][]geoMask
	columns [1][]int
}

func (m *overlapMasks) direct(j, row, col int) int {
	w := m.words
	return geoDot(m.a[row*w:][:w], m.b[j][col*w:][:w])
}

const guestK = 1152
const guestN = 3 * sidonMax
const guestWidth = sidonMax + 1
const guestWords = (guestK + 63) / 64

// All storage is static. The guest has no Go runtime or allocator.
var groupGuest struct {
	a           [2 * guestWords]geoMask
	b           [guestN * guestWords]geoMask
	columns     [guestN]int
	masks       overlapMasks
	dst         [2 * guestN]float32
	packed      [guestK * guestWidth]float32
	raw         [guestWidth]float32
	delta, peak [1]float32
}

func guestMasks(m, k, n int, b []int8) *overlapMasks {
	g := &groupGuest
	w := (k + 63) / 64
	mask := &g.masks
	mask.words, mask.a, mask.b[0], mask.columns[0] = w, g.a[:w*m], g.b[:w*n], g.columns[:n]
	for j := range n {
		line := mask.b[0][j*w:][:w]
		geoMaskLine(line, b[j:], k, n)
		count := 0
		for _, x := range line {
			count += bits.OnesCount64(x.nonzero)
		}
		g.columns[j] = count
	}
	return mask
}
func guestProduct(i, k, n, width int, a []int8) (dst, raw []float32, support int, over bool) {
	g := &groupGuest
	mask := &g.masks
	w := mask.words
	aa := a[i*k:][:k]
	line := mask.a[i*w:][:w]
	geoMaskLine(line, aa, k, 1)

	for _, x := range line {
		support += bits.OnesCount64(x.nonzero)
	}
	raw = g.raw[:width]
	for j := range raw {
		var s float32
		for l, v := range aa {
			s += float32(v) * g.packed[l*width+j]
		}
		raw[j] = s
		if !scaledFinite(s) {
			over = true
		}
	}
	dst = g.dst[i*n:][:n]
	for j := range dst {
		dst[j] = 99999
	}
	return
}

func run() {
	put(0x324d4953)
	vfp()
	guestSetup()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	off := 4
	for range count {
		hdr := (*[8]uint32)(unsafe.Pointer(&data[off]))
		off += 32
		mode, m, k, n := int(hdr[0]), int(hdr[1]), int(hdr[2]), int(hdr[3])
		if m < 1 || m > 2 || k < 1 || k > guestK || mode > 3 || n != guestColumns(mode) || off+(m+n)*k > len(data) {
			return
		}
		a := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), m*k)
		off += m * k
		b := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), n*k)
		off = (off + n*k + 3) &^ 3
		over, accept, redo := guestCheck(mode, m, k, n, a, b)
		if hdr[5] != 0 && !over || hdr[6] != 0 && !accept || hdr[7] != 0 && !redo {
			put(0xbad)
			return
		}
		for _, v := range groupGuest.dst[:m*n] {
			put(math.Float32bits(v))
		}
	}
	put(0x444e4521)
}
