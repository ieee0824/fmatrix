package fmatrix

import (
	"math"
	"math/bits"
)

// PackLeftAdaptive and PackRightAdaptive additionally consider signed
// 8-, 16- and 24-bit integers with a shared binary exponent per record.
// All 32 bits must be preserved. The wire extension needs Pi app v9+.
func PackLeftAdaptive(a []float32, m, k int) *Compact  { return pack(a, m, k, false, true) }
func PackRightAdaptive(b []float32, k, n int) *Compact { return pack(b, k, n, true, true) }

// fixedPoint finds the largest common binary unit 2^e. For normal fp32
// x, abs(x) = (2^23 + fraction) * 2^(exponent - 150). A negative exact
// power of two can use the sign bit of a two's-complement word directly.
func fixedPoint(x []float32) (size int, e int) {
	e = 128
	top := -512
	for _, v := range x {
		u := math.Float32bits(v)
		if u == 0 {
			continue
		}
		exp := int(u >> 23 & 255)
		if exp == 0 || exp == 255 {
			return 0, 0
		} // Includes -0 and subnormals.
		fraction := u & 0x7fffff
		e = min(e, exp-150+bits.TrailingZeros32(fraction|1<<23))
		high := exp - 127 + 2
		if u>>31 != 0 && fraction == 0 {
			high--
		}
		top = max(top, high)
	}
	if e < -126 || e > 127 || top-e > 24 {
		return 0, 0
	}
	return (top - e + 7) / 8, e
}

func adaptiveRecord(out []byte, pos int, x []float32) int {
	oldEnd := encodeRecord(nil, pos, x)
	bytes, e := fixedPoint(x)
	if bytes == 0 || pos+2+bytes*len(x) >= oldEnd {
		if out == nil {
			return oldEnd
		}
		return encodeRecord(out, pos, x)
	}
	end := pos + 2 + bytes*len(x)
	if out == nil {
		return end
	}
	out[pos] = byte(33 + bytes)
	out[pos+1] = byte(e + 127)
	unit := math.Ldexp(1, -e)
	pos += 2
	for _, v := range x {
		code := uint32(int32(float64(v) * unit))
		for i := 0; i < bytes; i++ {
			out[pos] = byte(code)
			code >>= 8
			pos++
		}
	}
	return end
}

func fixedDecode(dst []float32, in []byte, pos, bytes int) int {
	scale := math.Float32frombits(uint32(in[pos]) << 23)
	pos++
	for j := range dst {
		var code uint32
		for l := 0; l < bytes; l++ {
			code |= uint32(in[pos]) << (8 * l)
			pos++
		}
		shift := uint(32 - 8*bytes)
		dst[j] = float32(int32(code<<shift)>>shift) * scale
	}
	return pos
}
