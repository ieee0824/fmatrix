package fmatrix

import (
	"encoding/binary"
	"math"
)

// Patch8 holds a lossless product with group-local 8-bit references.
// Each group contains up to eight prototype rows. The remaining five
// bits encode a sign and an exponent in [-8,7]. The sparse corrections,
// coefficients and independently compressed B use the Patch16 format.
// The original dictionary, A and B can all be released after packing.
type Patch8 Patch16

func byteCode(row int, scale float32) (byte, bool) {
	x := math.Float32bits(scale)
	exp := (x >> 23) & 255
	if uint(row) >= 8 || x&0x7fffff != 0 || exp < 119 || exp > 134 {
		return 0, false
	}
	return byte(row) | byte((exp-119)<<3) | byte(x>>24)&0x80, true
}

func localCode(v byte) (int, float32) {
	u := uint32(v)
	bits := (u&128)<<24 | (119+((u>>3)&15))<<23
	return int(v & 7), math.Float32frombits(bits)
}

// Bytes counts the combined payload, including lengths and padding.
func (p *Patch8) Bytes() int { return len(p.data) }

// LeftBytes counts the complete left operand, including both length fields.
func (p *Patch8) LeftBytes() int { return p.left }

// AppendTo appends the Pi patch8-combined payload.
func (p *Patch8) AppendTo(dst []byte) []byte { return append(dst, p.data...) }

// Unpack restores both input matrices into disjoint row-major slices.
func (p *Patch8) Unpack(a, b []float32) { (*Patch16)(p).unpack(a, b, true) }

// PackPatch8 rejects unsupported scales or groups, without quantization.
func (d *Dictionary) PackPatch8(b []float32, n int) (*Patch8, bool) {
	data, left, ok := d.AppendPiPatch8(nil, b, n, true)
	if !ok {
		return nil, false
	}
	return &Patch8{d.m, d.k, n, left, data}, true
}

// AppendPiPatch8 emits byte references with a raw or compact right side.
// On rejection dst is unchanged. Use AppendPiPatch16 for larger groups.
func (d *Dictionary) AppendPiPatch8(dst []byte, b []float32, n int, compact bool) ([]byte, int, bool) {
	return d.appendPiPatch(dst, b, n, compact, true)
}

// MulPatch8 overwrites C using only the encoded inputs and this workspace.
func (w *DictionaryWorkspace) MulPatch8(c []float32, p *Patch8) {
	if !shape(c, p.m, p.n) {
		panic("fmatrix: invalid Patch8 product")
	}
	end := 8 + int(binary.LittleEndian.Uint32(p.data))
	a := Row16{p.m, p.k, p.data[8:end]}
	w.mulRows(c, &a, nil, p.n, p.data[p.left:], p.data[end:p.left], true)
}

func accumulateBytes(c, table []float32, refs []byte, m, n, width, groups int) {
	first := reduceByteRows(c, table, refs, m, n, width, groups)
	for i := first; i < m; i++ {
		dst := c[i*n:][:width]
		for g := range groups {
			id, scale := localCode(refs[i*groups+g])
			pos := (8*g + id) * width
			for j, x := range table[pos : pos+width] {
				dst[j] += scale * x
			}
		}
	}
}
