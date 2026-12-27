//go:build !armprobe || paintprobe

package indexpanel

import (
	"encoding/binary"
	"math"
)

// PocketPlan encodes a third direct addend without building corrected
// words. A 12-bit row has two 6-bit indices. The last eight values of
// the second index select one of four pairs and carry a color bit.
type PocketPlan struct {
	m, k, left, right int
	code, side        []byte
}

// PackPocket accepts rows with one column on each side and zero or one
// further color, using consecutive column groups. At most four different
// (right, color mod 4) pairs per left column are allowed. Unlike PackPaint, no
// condition on cycles or on different colors of a given edge is needed.
func PackPocket(a []int8, m, k, left, right int) (*PocketPlan, error) {
	if m < 1 || m > math.MaxInt32 || m > math.MaxInt/4 || k < 2 || k > 128 || left < 1 || left > 64 ||
		right < 1 || right > 56 || k < left+right || k-left-right > 8 || m > len(a)/k || m*k != len(a) {
		return nil, ErrShape
	}
	p := &PocketPlan{m: m, k: k, left: left, right: right, code: make([]byte, m+(m+1)/2), side: make([]byte, 4*left)}
	// Only needed while packing. A side byte itself need not distinguish
	// pairs whose color differs in bit 2: the row already stores this bit.
	// Store the local slots as planes. If left == 64, the entire index
	// is then just the low byte of the 12-bit row.
	var used [64]uint8
	end := left + right
	for i := range m {
		l, r, c, ok := paintRow(a[i*k:(i+1)*k], left, end)
		if !ok {
			return nil, ErrShape
		}
		y := r - left
		if c >= 0 {
			c -= end
			key := byte(y | (c&3)<<6)
			t := 0
			for t < int(used[l]) && p.side[l+t*left] != key {
				t++
			}
			if t == 4 {
				return nil, ErrPaintCompact
			}
			if t == int(used[l]) {
				p.side[l+t*left] = key
				used[l]++
			}
			y = 56 + (c & 4) + t
		}
		w := l | y<<6
		j := i + i/2
		if i&1 == 0 {
			p.code[j], p.code[j+1] = byte(w), byte(w>>8)
		} else {
			p.code[j] |= byte(w << 4)
			p.code[j+1] = byte(w >> 4)
		}
	}
	return p, nil
}

func (p *PocketPlan) Bytes() int    { return len(p.code) + len(p.side) }
func (p *PocketPlan) WorkLen4() int { return 0 }

func (p *PocketPlan) pocketRow(dst []int32, b []int8, w uint16) {
	x, y := int(w&63), int((w>>6)&63)
	z := 0
	if y >= 56 {
		v := p.side[x+p.left*(y&3)]
		z = p.left + p.right + (y & 4) + int(v>>6)
		y = int(v & 63)
	}
	pickSum(dst, b, x, p.left+y, z)
}

func (p *PocketPlan) Mul4(dst []int32, b []int8, _ []uint32) error { return p.mulPocket(dst, b, true) }
func (p *PocketPlan) MulGo4(dst []int32, b []int8, _ []uint32) error {
	return p.mulPocket(dst, b, false)
}

func (p *PocketPlan) mulPocket(dst []int32, b []int8, native bool) error {
	if p == nil || p.m == 0 || len(dst) != 4*p.m || len(b) != 4*p.k {
		return ErrShape
	}
	n := 0
	if native {
		n = p.pocketNative(dst, b)
	}
	src := p.code[n+n/2:]
	dst = dst[4*n:]
	for len(dst) >= 8 {
		p.pocketRow(dst, b, binary.LittleEndian.Uint16(src))
		p.pocketRow(dst[4:], b, binary.LittleEndian.Uint16(src[1:])>>4)
		src, dst = src[3:], dst[8:]
	}
	if len(dst) > 0 {
		p.pocketRow(dst, b, binary.LittleEndian.Uint16(src))
	}
	return nil
}
