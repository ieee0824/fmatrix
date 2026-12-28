// Package tritdenseone is an uncompressed signed-byte baseline for a
// reusable left matrix and a single right column of length 128.
package tritdenseone

import "errors"

var ErrShape = errors.New("tritdenseone: invalid dimensions or buffers")

// Plan owns four-row tiles followed by any remaining rows in natural order.
// A tile interleaves one four-byte word from each row in increasing order.
type Plan struct {
	data []int8
	m    int
}

// Pack accepts arbitrary signed bytes, including -128, in row-major order.
func Pack(a []int8, m int) (*Plan, error) {
	if m < 1 || len(a)%128 != 0 || len(a)/128 != m {
		return nil, ErrShape
	}
	p := &Plan{data: make([]int8, len(a)), m: m}
	full := (m &^ 3) * 128
	for i := 0; i < full; i += 512 {
		for r := range 4 {
			src := a[i+128*r:][:128]
			base := i + 4*r
			for j := 0; j < 128; j += 4 {
				copy(p.data[base+4*j:][:4], src[j:j+4])
			}
		}
	}
	copy(p.data[full:], a[full:])
	return p, nil
}

func (p *Plan) Bytes() int        { return len(p.data) }
func (p *Plan) BackingBytes() int { return cap(p.data) }
func (p *Plan) WorkLen1() int     { return 64 }

// Cost counts A32 instruction positions including right preparation,
// assuming a word-aligned right vector. Unaligned right vectors use
// 263 positions instead of 86 in the builder, with the same scan.
func (p *Plan) Cost() (right, scan int) {
	q, r := p.m/4, p.m%4
	scan = 6 + 583*q + 165*r
	if q != 0 {
		scan += 7
	}
	return 86, scan
}

// Mul1 prepares b in w, then overwrites all m results in their original
// row order. dst, b and w must not overlap. No heap allocation is needed.
func (p *Plan) Mul1(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || p.m != len(dst) || len(b) != 128 || len(w) < 64 {
		return ErrShape
	}
	if !native(p, dst, b, w) {
		buildGo(w, b)
		scanGo(p, dst, w)
	}
	return nil
}

// The paired signed halfword lanes are (0,2) then (1,3).
func buildGo(w []uint32, b []int8) {
	for j := range 32 {
		r := b[j*4 : j*4+4]
		w[j*2] = uint32(uint16(r[0])) | uint32(uint16(r[2]))<<16
		w[j*2+1] = uint32(uint16(r[1])) | uint32(uint16(r[3]))<<16
	}
}

func dotFour(a []int8, x, y uint32) int32 {
	return int32(a[0])*int32(int16(x)) + int32(a[2])*int32(int16(x>>16)) +
		int32(a[1])*int32(int16(y)) + int32(a[3])*int32(int16(y>>16))
}

func scanGo(p *Plan, dst []int32, w []uint32) {
	full := p.m &^ 3
	for i := 0; i < full; i += 4 {
		var accum [4]int32
		for j := range 32 {
			x, y := w[j*2], w[j*2+1]
			left := p.data[i*128+j*16:][:16]
			accum[0] += dotFour(left, x, y)
			accum[1] += dotFour(left[4:], x, y)
			accum[2] += dotFour(left[8:], x, y)
			accum[3] += dotFour(left[12:], x, y)
		}
		copy(dst[i:i+4], accum[:])
	}
	for i := full; i < p.m; i++ {
		var acc int32
		for j := range 32 {
			acc += dotFour(p.data[i*128+j*4:][:4], w[2*j], w[2*j+1])
		}
		dst[i] = acc
	}
}
