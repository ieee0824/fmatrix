//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe)

package indexpanel

import (
	"encoding/binary"
	"unsafe"
)

// Rows23Mode describes a stream of binary rows with two or three ones.
// The width is always 128. No partition of the column set is assumed.
type Rows23Mode uint8

const (
	Rows23ELL   Rows23Mode = iota // pad to maximum degree, index 128 selects zero
	Rows23Raw                     // three bytes, test for an entire group of pairs
	Rows23Pred                    // same bytes, test only the individual third terms
	Rows23Block                   // four mandatory pairs, then zero or four extra bytes
	Rows23Split                   // four mandatory pairs, all extra terms in a second stream
	Rows23Orbit                   // five circular gap codes per three 32-bit words
)

type Rows23Plan struct {
	m     int
	mode  Rows23Mode
	width int
	pad   bool
	code  []byte
}

// A missing third term is distinguishable from column zero in a sorted row.
func read23(row []int8) ([3]byte, bool) {
	var r [3]byte
	d := 0
	for col, v := range row {
		if v == 0 {
			continue
		}
		if v != 1 || d == 3 {
			return r, false
		}
		r[d] = byte(col)
		d++
	}
	return r, d >= 2
}

// Omit a largest gap, breaking ties by smallest start. Two remaining
// positive gaps cannot include 64: the omitted gap would also be >=64.
// A pair uses the short arc, including a possible diameter of length 64.
func orbit19(r [3]byte) uint32 {
	x, y, z := int(r[0]), int(r[1]), int(r[2])
	a := y - x
	if z == 0 {
		if a > 64 {
			x, a = y, 128-a
		}
		return uint32(x | (a-1)<<7)
	}
	b, c := z-y, 128+x-z
	if c < max(a, b) {
		if a >= b {
			x, a, b = y, b, c
		} else {
			x, a, b = z, c, a
		}
	}
	return uint32(x | (a-1)<<7 | b<<13)
}

// Keep the third argument of pickSum free for the missing-term sentinel.
// Crossing the origin is legal even if the last selected column is zero.
func fromOrbit19(q uint32) (int, int, int) {
	x := int(q & 127)
	y := (x + 1 + int(q>>7&63)) & 127
	d := int(q >> 13 & 63)
	if d == 0 {
		return x, y, 0
	}
	z := (y + d) & 127
	if z == 0 {
		return 0, y, x
	}
	return x, y, z
}

// A, B, C contain rows 0,1,2 in bits 0..18. A and B hold the low
// 13 bits of rows 3,4 at bit 19. C holds both remaining six-bit gaps.
func packOrbit19(out []byte, rows [5][3]byte) {
	d, e := orbit19(rows[3]), orbit19(rows[4])
	binary.LittleEndian.PutUint32(out, orbit19(rows[0])|d<<19)
	binary.LittleEndian.PutUint32(out[4:], orbit19(rows[1])|e<<19)
	binary.LittleEndian.PutUint32(out[8:], orbit19(rows[2])|(d>>13)<<19|(e>>13)<<25)
}

func unpackOrbit19(in []byte) [5]uint32 {
	a, b, c := binary.LittleEndian.Uint32(in), binary.LittleEndian.Uint32(in[4:]), binary.LittleEndian.Uint32(in[8:])
	const mask = 1<<19 - 1
	return [5]uint32{a & mask, b & mask, c & mask, a>>19 | (c>>19&63)<<13, b>>19 | (c>>25&63)<<13}
}

// PackRows23 preserves row order. Allocate exactly the number of encoded
// bytes, with three literal bytes for each row in an incomplete block.
// Fixed-size modes need only one pass over the source.
func PackRows23(a []int8, m, k int, mode Rows23Mode) (*Rows23Plan, error) {
	if k != 128 || m < 1 || len(a)%128 != 0 || len(a)/128 != m || mode > Rows23Orbit {
		return nil, ErrShape
	}
	p := &Rows23Plan{m: m, mode: mode, width: 3}
	n, full := 3*m, m-m%4
	switch mode {
	case Rows23ELL, Rows23Block, Rows23Split:
		triples, extra, blocks := 0, 0, 0
		last := -1
		for i := range m {
			r, ok := read23(a[128*i : 128*i+128])
			if !ok {
				return nil, ErrShape
			}
			if r[2] == 0 {
				continue
			}
			triples++
			if i < full {
				extra++
				if i/4 != last {
					blocks++
					last = i / 4
				}
			}
		}
		switch mode {
		case Rows23ELL:
			if triples == 0 {
				p.width = 2
			}
			p.pad = triples > 0 && triples < m
			n = m * p.width
		case Rows23Block:
			n = 2*full + 4*blocks + 3*(m-full)
		case Rows23Split:
			n = 2*full + extra + 3*(m-full)
		}
	case Rows23Orbit:
		full = m - m%5
		n = 12*(m/5) + 3*(m-full)
	}
	p.code = make([]byte, n)
	at, start := 0, 0
	switch mode {
	case Rows23Block, Rows23Split:
		next := 2 * full
		for i := 0; i < full; i += 4 {
			var tail [4]byte
			anyThird := false
			for j := range 4 {
				r, _ := read23(a[128*(i+j) : 128*(i+j+1)])
				x, y, c := r[0], r[1], r[2]
				if c != 0 {
					if mode == Rows23Split {
						x |= 128
						p.code[next] = c
						next++
					} else {
						anyThird = true
						tail[j] = c
					}
				}
				p.code[at], p.code[at+1] = x, y
				at += 2
			}
			if anyThird {
				p.code[at-8] |= 128
				copy(p.code[at:], tail[:])
				at += 4
			}
		}
		if mode == Rows23Split {
			at = next
		}
		start = full
	case Rows23Orbit:
		for i := 0; i < full; i += 5 {
			var rows [5][3]byte
			for j := range rows {
				r, ok := read23(a[128*(i+j) : 128*(i+j+1)])
				if !ok {
					return nil, ErrShape
				}
				rows[j] = r
			}
			packOrbit19(p.code[at:], rows)
			at += 12
		}
		start = full
	}
	for i := start; i < m; i++ {
		r, ok := read23(a[128*i : 128*i+128])
		if !ok {
			return nil, ErrShape
		}
		if p.pad && r[2] == 0 {
			r[2] = 128
		}
		copy(p.code[at:], r[:p.width])
		at += p.width
	}
	if at != len(p.code) {
		return nil, ErrShape
	}
	return p, nil
}

func (p *Rows23Plan) Bytes() int { return len(p.code) }
func (p *Rows23Plan) WorkLen4() int {
	if p.pad {
		return 129
	}
	return 0
}

// Mul4 includes preparing a padded right operand in the ELL control.
// The other five modes use no scratch. As with other plans, dst, b,
// and caller-owned work must be disjoint.
func (p *Rows23Plan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.pad {
		t := unsafe.Slice((*int8)(unsafe.Pointer(&w[0])), 516)
		copy(t, b)
		w[128] = 0
		b = t
	}
	i := p.rows23Native(dst, b)
	if i == p.m {
		return nil
	}
	return p.rows23Rest(dst, b, i)
}

// A zero start also provides a matched portable decoder.
func (p *Rows23Plan) rows23Rest(dst []int32, b []int8, i int) error {
	at := len(p.code) - (p.m-i)*p.width
	if i == 0 {
		at = 0
		switch p.mode {
		case Rows23Orbit:
			for ; i+5 <= p.m; i += 5 {
				for j, q := range unpackOrbit19(p.code[at:]) {
					x, y, z := fromOrbit19(q)
					pickSum(dst[4*(i+j):], b, x, y, z)
				}
				at += 12
			}
		case Rows23Split, Rows23Block:
			next := 8 * (p.m / 4)
			for ; i+4 <= p.m; i += 4 {
				withWord := p.mode == Rows23Block && p.code[at]&128 != 0
				for j := range 4 {
					x, y, z := p.code[at+2*j], p.code[at+2*j+1], byte(0)
					if withWord {
						z = p.code[at+8+j]
					}
					if p.mode == Rows23Split && x >= 128 {
						z = p.code[next]
						next++
					}
					pickSum(dst[4*(i+j):], b, int(x&127), int(y), int(z))
				}
				at += 8
				if withWord {
					at += 4
				}
			}
			if p.mode == Rows23Split {
				at = next
			}
		}
	}
	for ; i < p.m; i++ {
		z := 0
		if p.width == 3 {
			z = int(p.code[at+2])
		}
		pickSum(dst[4*i:], b, int(p.code[at]), int(p.code[at+1]), z)
		at += p.width
	}
	return nil
}
