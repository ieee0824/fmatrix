// Package tritslim packs the last one to three inner columns across rows.
// It trades a small right table for more space in the full-width panels.
package tritslim

import (
	"errors"
	"unsafe"
)

var ErrShape = errors.New("tritslim: invalid shape, coefficient or workspace")

// Starting at positions 0..8 every ordered pair occurs once, and starting
// at 0..26 every triple occurs once. A one-column row is encoded as a
// symbol for zero, plus or minus the single row of the current right.
const sequence = "00102112202221210120111002000"

// Position of each little-endian base-3 word in sequence.
var pairs = [9]byte{0, 2, 8, 1, 5, 4, 3, 6, 7}
var triples = [27]byte{26, 22, 25, 1, 21, 14, 24, 17, 7, 0, 15, 18, 19, 20, 4, 3, 13, 11, 23, 2, 8, 16, 5, 12, 9, 6, 10}

type Plan struct {
	data           []byte
	rows, k, slots int
}

func (p *Plan) Bytes() int        { return len(p.data) }
func (p *Plan) BackingBytes() int { return cap(p.data) }
func (p *Plan) WorkLen1() int     { return p.slots }
func (p *Plan) WorkLen2() int     { return 2 * p.slots }
func (p *Plan) WorkLen4() int     { return 4 * p.slots }

func digit(x int8) byte {
	if x < 0 {
		return 2
	}
	return byte(x)
}

// Pack owns its row-major ternary input after compression, including the
// final partial group. No coefficient array or per-row address is retained.
func Pack(a []int8, m, k int) (*Plan, error) {
	if m < 1 || m > 4096 || k < 1 || k > 3 || len(a) != m*k {
		return nil, ErrShape
	}
	for _, v := range a {
		if v < -1 || v > 1 {
			return nil, ErrShape
		}
	}
	p := &Plan{rows: m, k: k}
	switch k {
	case 1:
		p.slots = len(sequence)
		p.data = make([]byte, (m+4)/5)
		for i := range p.data {
			var z [5]byte
			for j, x := range a[i*5 : min((i+1)*5, m)] {
				z[j] = digit(x)
			}
			y := pairs[z[0]+3*z[1]]
			x := triples[z[2]+3*z[3]+9*z[4]]
			p.data[i] = 9*x + y
		}
	case 2:
		p.slots = 9
		p.data = make([]byte, (m+1)/2)
		for i := range m {
			q := digit(a[i*2]) + 3*digit(a[i*2+1])
			p.data[i/2] |= q << (4 * (i % 2))
		}
	case 3:
		p.slots = 27
		p.data = make([]byte, (5*m+7)/8)
		for i := range m {
			q := digit(a[i*3]) + 3*digit(a[i*3+1]) + 9*digit(a[i*3+2])
			at, bits := 5*i/8, 5*i%8
			p.data[at] |= q << bits
			if bits > 3 {
				p.data[at+1] |= q >> (8 - bits)
			}
		}
	}
	return p, nil
}

func (p *Plan) Mul1(dst []int32, b []int8, w []uint32) error { return p.mul(dst, b, w, 1) }
func (p *Plan) Mul2(dst []int32, b []int8, w []uint32) error { return p.mul(dst, b, w, 2) }
func (p *Plan) Mul4(dst []int32, b []int8, w []uint32) error { return p.mul(dst, b, w, 4) }

func (p *Plan) mul(dst []int32, b []int8, w []uint32, n int) error {
	if p == nil || p.rows < 1 || len(dst) != n*p.rows || len(b) != n*p.k || len(w) < n*p.slots {
		return ErrShape
	}
	// Exactly the same aligned, pointer-free 32-bit words. The table
	// stores final signed answers, including +128 for (-1)*(-128).
	t := unsafe.Slice((*int32)(unsafe.Pointer(&w[0])), p.slots*n)
	if p.k == 1 {
		for i := range len(sequence) {
			s := int32(sequence[i] - '0')
			if s == 2 {
				s = -1
			}
			for j, x := range b {
				t[i*n+j] = s * int32(x)
			}
		}
		for i, q := range p.data {
			// floor(q/9) over 0..242, exact. The two overlapping windows
			// store the answers for rows 0..1 then 2..4 of the group.
			x := int(q) * 57 >> 9
			y := int(q) - 9*x
			d := dst[i*5*n:]
			copy(d, t[y*n:(y+2)*n])
			if len(d) > 2*n {
				copy(d[2*n:], t[x*n:(x+3)*n])
			}
		}
		return nil
	}
	// Append one base-3 digit at a time. Each existing output has
	// two children reached by adding and subtracting the new input.
	clear(t[:n])
	span := n
	for j := range p.k {
		right := b[n*j : n*j+n]
		for off := 0; off < span; off += n {
			for col, x := range right {
				v := t[off+col]
				t[span+off+col] = v + int32(x)
				t[2*span+off+col] = v - int32(x)
			}
		}
		span *= 3
	}
	if p.k == 2 {
		for i, q := range p.data {
			z := dst[2*i*n:]
			a, b := n*int(q&15), n*int(q>>4)
			copy(z, t[a:a+n])
			if len(z) > n {
				copy(z[n:], t[b:b+n])
			}
		}
		return nil
	}
	var acc uint32
	bits, row := 0, 0
	for _, q := range p.data {
		acc |= uint32(q) << bits
		bits += 8
		for bits >= 5 && row < p.rows {
			off := int(acc&31) * n
			copy(dst[row*n:], t[off:off+n])
			bits -= 5
			acc >>= 5
			row++
		}
	}
	return nil
}
