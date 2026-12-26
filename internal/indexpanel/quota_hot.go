//go:build !armprobe || hotprobe

package indexpanel

import "math/bits"

// PackQuotaLocal keeps the original six-pair kernel and dictionary.
// It maximizes the number of accesses to the first 756 entries per row.
func PackQuotaLocal(cols []byte, m, k, d int) (*Quota, error) {
	if k != 128 || d != 16 || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	p := &Quota{words: make([]uint32, 3*m), pairs: 6}
	var h localRanks
	h.init()
	for i := range m {
		row := (*[16]byte)(cols[i*16 : i*16+16])
		l, r, c := h.masks(row)
		near, wide := localEdges(l, r, c)
		h.encode((*[3]uint32)(p.words[i*3:i*3+3]), row, near|wide<<16)
	}
	return p, nil
}

type localRanks struct {
	label [128]byte
	bias  [256]uint16 // inner at y, crossing at y+128
	kind  [32]uint64
}

func (h *localRanks) init() {
	var q quotaIndex
	q.build(6)
	var half byte
	for i := range h.label {
		if i > 0 && q.half[i] != q.half[i-1] {
			half++
		}
		h.label[i] = half
		h.bias[i] = uint16(q.inner[i])
		h.bias[128+i] = uint16(q.cross[i])
	}
	h.kind[0] = 1
	h.kind[16] = 1 << 16
	h.kind[1] = 1 << 32
}

// Adjacent positions inside a left half or inside a right half receive
// distinct masks. The third mask marks the midpoint within one parent.
func (h *localRanks) masks(row *[16]byte) (uint32, uint32, uint32) {
	var packed uint64
	x := h.label[row[0]]
	for i := range 15 {
		y := h.label[row[i+1]]
		packed |= h.kind[(x^y|(x&1)<<4)&31] << i
		x = y
	}
	return uint32(packed) & 32767, uint32(packed>>16) & 32767, uint32(packed >> 32)
}

// Select every other bit starting at the low end of each run. Adding
// just the odd starts carries through those runs, swapping parity there.
func lowPairs(x uint32) uint32 {
	const odd = 0xaaaaaaaa
	return x & (odd ^ (x + (x &^ (x << 1) & odd)))
}

func localEdges(left, right, cross uint32) (uint32, uint32) {
	near := lowPairs(left) | bits.Reverse32(lowPairs(bits.Reverse32(right)))
	used := near | near<<1
	return near, cross &^ (used | used>>1)
}

// All same-half pairs precede all cross pairs in this bit queue. A pair
// always joins two consecutive positions. No residual copy is needed.
func (h *localRanks) encode(w *[3]uint32, row *[16]byte, eligible uint32) {
	var a [6]uint32
	left := uint32(65535)
	for j := range a {
		bit := bits.TrailingZeros32(eligible)
		eligible &= eligible - 1
		i := bit & 15
		index := row[i+1] | byte((bit&16)<<3)
		a[j] = uint32(h.bias[index]) + uint32(row[i])
		left &^= 3 << i
	}
	w[0] = a[0] | a[2]<<10 | a[3]<<21
	w[1] = a[1] | a[4]<<10 | a[5]<<21
	var singles uint32
	for j := range 4 {
		i := bits.TrailingZeros32(left)
		singles |= uint32(row[i]) << (8 * j)
		left &= left - 1
	}
	w[2] = singles
}
