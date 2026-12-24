package bilevel

import (
	"math/bits"

	"fmatrix/internal/levelmask"
)

// PackWords uses the same single-pass level detection as the cyclic
// bitmap, skipping the transition count and all stride recovery.
func PackWords(src []int32, k int, left bool) (*Family, error) {
	if k <= 0 || len(src) == 0 || len(src)%k != 0 {
		return nil, ErrLevel
	}
	count := len(src) / k
	step, stride := 1, count
	if left {
		step, stride = k, 1
	}
	words := (k-1)/32 + 1
	p := &Family{signals: make([]signal, count), k: k, data: make([]uint32, words*count)}
	for i := range count {
		lo := i * words
		x, y, u, _, ok := levelmask.Pack(src[i*step:], k, stride, p.data[lo:lo+words], false)
		if !ok {
			return nil, ErrLevel
		}
		p.signals[i] = signal{x, y, u, lo, int64(x)*int64(k-u) + int64(y)*int64(u)}
	}
	return p, nil
}

// Combine three one-bit contributions in each position into one
// low bit and one carry. Eight input words feed a single popcount.
func carry(a, b, c uint32) (high, low uint32) {
	t := a ^ b
	return (a & b) | (t & c), t ^ c
}

func grouped(a, b []uint32) int {
	var ones, twos, fours uint32
	var blocks int
	for len(a) >= 8 && len(b) >= 8 {
		u, v := a[:8], b[:8]
		s, low := carry(ones, u[0]&v[0], u[1]&v[1])
		t, low := carry(low, u[2]&v[2], u[3]&v[3])
		h, mid := carry(twos, s, t)
		s, low = carry(low, u[4]&v[4], u[5]&v[5])
		t, ones = carry(low, u[6]&v[6], u[7]&v[7])
		g, next := carry(mid, s, t)
		twos = next
		eights, high := carry(fours, h, g)
		fours = high
		blocks += bits.OnesCount32(eights)
		a, b = a[8:], b[8:]
	}
	return 8*blocks + 4*bits.OnesCount32(fours) + 2*bits.OnesCount32(twos) + bits.OnesCount32(ones) + cardinality(a, b)
}

// MulGrouped switches to carry-save popcounts for long masks.
func MulGrouped(dst []int64, a, b *Family) {
	if a.k <= 512 {
		Mul(dst, a, b)
		return
	}
	n := len(b.signals)
	for i := range a.signals {
		x := &a.signals[i]
		row := a.row(i)
		dx := int64(x.other) - int64(x.base)
		for j := range b.signals {
			y := &b.signals[j]
			c := grouped(row, b.row(j))
			dst[i*n+j] = int64(x.base)*y.total + dx*(int64(x.ones)*int64(y.base)+int64(c)*(int64(y.other)-int64(y.base)))
		}
	}
}
