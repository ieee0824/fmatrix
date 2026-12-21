package fmatrix

import (
	"encoding/binary"
	"math"
	"slices"
)

// CSRBytes stores two unsigned-byte matrices by row, omitting all zeros.
// Indices are 16-bit. Row pointers count entries, not bytes.
type CSRBytes struct {
	m, k, n int
	a, b    csrOperand
}
type csrOperand struct {
	ptr []uint32
	col []uint16
	val []byte
}

func unsignedPair(a, b []float32, m, k, n int) bool {
	if min(m, k, n) < 1 || max(m, k, n) > 8192 || !shape(a, m, k) || !shape(b, k, n) {
		return false
	}
	for _, src := range [][]float32{a, b} {
		for _, v := range src {
			if !(v >= 0 && v <= 255) || math.Float32bits(v) != math.Float32bits(float32(byte(v))) {
				return false
			}
		}
	}
	return true
}

func makeCSR(x []float32, h, w int) csrOperand {
	y := csrOperand{ptr: make([]uint32, h+1)}
	for i := range h {
		for j, v := range x[i*w : (i+1)*w] {
			if v != 0 {
				y.col = append(y.col, uint16(j))
				y.val = append(y.val, byte(v))
			}
		}
		y.ptr[i+1] = uint32(len(y.col))
	}
	return y
}

// PackCSRBytes accepts integers from 0 to 255 only, without quantization.
func PackCSRBytes(a, b []float32, m, k, n int) (*CSRBytes, bool) {
	if !unsignedPair(a, b, m, k, n) {
		return nil, false
	}
	return &CSRBytes{m, k, n, makeCSR(a, m, k), makeCSR(b, k, n)}, true
}
func (t csrOperand) bytes() int { return 4*len(t.ptr) + (3*len(t.col)+3)&^3 }
func (t csrOperand) appendTo(dst []byte) []byte {
	begin := len(dst)
	for _, v := range t.ptr {
		dst = binary.LittleEndian.AppendUint32(dst, v)
	}
	for _, v := range t.col {
		dst = binary.LittleEndian.AppendUint16(dst, v)
	}
	dst = append(dst, t.val...)
	for len(dst)-begin < t.bytes() {
		dst = append(dst, 0)
	}
	return dst
}

// Bytes counts both wire operands, including per-matrix alignment.
func (p *CSRBytes) Bytes() int { return p.a.bytes() + p.b.bytes() }

// LeftBytes counts A on the wire.
func (p *CSRBytes) LeftBytes() int { return p.a.bytes() }

// AppendTo appends A then B in compressed sparse row order.
func (p *CSRBytes) AppendTo(dst []byte) []byte {
	return p.b.appendTo(p.a.appendTo(slices.Grow(dst, p.Bytes())))
}

// Unpack restores both original matrices.
func (p *CSRBytes) Unpack(a, b []float32) {
	if !shape(a, p.m, p.k) || !shape(b, p.k, p.n) {
		panic("fmatrix: invalid CSR destinations")
	}
	for side, t := range []csrOperand{p.a, p.b} {
		dst, w := a, p.k
		if side == 1 {
			dst, w = b, p.n
		}
		clear(dst)
		for i := range len(t.ptr) - 1 {
			for z := t.ptr[i]; z < t.ptr[i+1]; z++ {
				dst[i*w+int(t.col[z])] = float32(t.val[z])
			}
		}
	}
}

// Mul runs the Gustavson row algorithm with a dense integer accumulator.
// Each output is converted to FP32 only once.
func (p *CSRBytes) Mul(c []float32) {
	if !shape(c, p.m, p.n) {
		panic("fmatrix: invalid CSR output")
	}
	var tmp [8192]uint32
	row := tmp[:p.n]
	for i := range p.m {
		clear(row)
		for u := p.a.ptr[i]; u < p.a.ptr[i+1]; u++ {
			l, v := int(p.a.col[u]), uint32(p.a.val[u])
			for z := p.b.ptr[l]; z < p.b.ptr[l+1]; z++ {
				row[p.b.col[z]] += v * uint32(p.b.val[z])
			}
		}
		for j, v := range row {
			c[i*p.n+j] = float32(v)
		}
	}
}
