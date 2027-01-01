//go:build arm && armprobe && middleprobe

package main

import (
	"math"
	"unsafe"
)

func put(uint32)
func vfp()
func main() {}

const guestM, guestK, guestH, guestQ = 4, 1152, 128, 32

type rowData struct {
	m, k, n int
	b       [1][]int8
}
type overlapMasks struct {
	k, n        int
	left, right []int8
	weight      [guestM]int
	columns     [1][]int
}

func (m *overlapMasks) bound(_, row, col int) int { return min(m.weight[row], m.columns[0][col]) }
func (m *overlapMasks) common(_, row, col int) (count int) {
	for i := range m.k {
		count += int(m.left[row*m.k+i] & m.right[i*m.n+col] & 1)
	}
	return
}
func (m *overlapMasks) direct(_, row, col int) (x int) {
	for i := range m.k {
		x += int(m.left[row*m.k+i] * m.right[i*m.n+col])
	}
	return
}

// Taking its address from a local variable would require runtime allocation.
var guestMasks overlapMasks
var middleGuest struct {
	spans   [2]middleSpan
	pending [2 * guestH]middleCap
	weight  [3 * guestH]int
	mass    [guestH + guestQ]int
	packed  [guestK * (guestH + guestQ)]float32
	delta   [guestQ]float32
	raw     [guestH + guestQ]float32
	dst     [3 * guestH]float32
}

func run() {
	put(0x324d4953)
	vfp()
	data := (*[1 << 24]byte)(unsafe.Pointer(uintptr(0x06000000)))[:]
	count := *(*uint32)(unsafe.Pointer(&data[0]))
	off := 4
	for range count {
		hdr := (*[3]uint32)(unsafe.Pointer(&data[off]))
		k, h, q := int(hdr[0]), int(hdr[1]), int(hdr[2])
		off += 12
		n := 3 * h
		if k < 1 || k > guestK || h < 2 || h > guestH || q < 1 || q > guestQ || 2*q > h || off+(guestM+n)*k > len(data) {
			return
		}
		left := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), guestM*k)
		off += guestM * k
		right := unsafe.Slice((*int8)(unsafe.Pointer(&data[off])), k*n)
		off = (off + k*n + 3) &^ 3
		g := &middleGuest
		masks := &guestMasks
		*masks = overlapMasks{k: k, n: n, left: left, right: right}
		masks.columns[0] = g.weight[:n]
		clear(g.weight[:n])
		for i, x := range left {
			masks.weight[i/k] += int(x & 1)
		}
		for i, y := range right {
			g.weight[i%n] += int(y & 1)
		}
		p := middlePlan{h: h, q: q, width: h + q, spans: g.spans[:0], pending: g.pending[:0], masks: masks, packed: g.packed[:k*(h+q)], delta: g.delta[:q]}
		var s middleStats
		fallback := !p.prepare(k, right, g.weight[:n], g.mass[:h+q]) || !p.ready(0, &s)
		for row := range guestM {
			out, raw := g.dst[:n], g.raw[:p.width]
			if fallback {
				for i := range n {
					out[i] = float32(masks.direct(0, row, i))
				}
			} else {
				for i := range raw {
					var z float32
					for l := range k {
						z += float32(left[row*k+l]) * p.packed[l*p.width+i]
					}
					raw[i] = z
				}
				for j := range p.spans {
					span := &p.spans[j]
					for lane := span.first; lane < span.end; lane++ {
						middleScalar(&p, span, out, raw, lane)
					}
				}
				p.repair(0, row, raw, out, true, &s)
			}
			for _, x := range out {
				put(math.Float32bits(x))
			}
		}
		if fallback {
			put(1)
		} else {
			put(0)
		}
		put(uint32(s.mismatch))
		put(uint32(s.singles))
		put(uint32(s.unresolved))
		put(uint32(s.dots))
	}
	put(0x444e4521)
}
