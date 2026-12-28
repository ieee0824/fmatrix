//go:build !armprobe || (digit3probe && tritprobe && code16probe && statesprobe)

package indexpanel

import "encoding/binary"

// TritDigits stores the first two trits as one selector and the remaining
// 126 as 42 triples. All arrangements use the same fixed Gray order.
// In delta mode only the first selector in each pass is absolute.
type TritDigits struct {
	data   []byte
	m      int
	layout *tritDigitLayout
}

type tritDigitPass struct {
	count  int // selectors in this pass
	start  int // full-word plane starts at start*m bytes
	stride int // full-word bytes per row
	tail   int // halfword plane starts at tail*m, or absent when zero
}

type tritDigitLayout struct {
	small, delta  bool
	stride, words int
	passes        []tritDigitPass
}

var tritDigitLayouts = [...]tritDigitLayout{
	{false, false, 30, 774, []tritDigitPass{{15, 0, 8, 24}, {14, 8, 8, 26}, {14, 16, 8, 28}}},
	{true, false, 30, 486, []tritDigitPass{{9, 0, 4, 20}, {9, 4, 4, 22}, {9, 8, 4, 24}, {8, 12, 4, 26}, {8, 16, 4, 28}}},
	{false, true, 32, 864, []tritDigitPass{{11, 0, 8, 0}, {16, 8, 12, 0}, {16, 20, 12, 0}}},
	{true, true, 32, 504, []tritDigitPass{{10, 0, 8, 0}, {9, 8, 4, 24}, {8, 12, 4, 26}, {8, 16, 4, 28}, {8, 20, 4, 30}}},
}

// Rank in the two Hamiltonian paths, indexed by unsigned radix three.
var tritDigitRank2 = [...]byte{4, 3, 2, 5, 6, 1, 8, 7, 0}
var tritDigitRank3 = [...]byte{12, 11, 10, 17, 18, 19, 24, 23, 22, 13, 14, 9, 16, 15, 20, 25, 26, 21, 2, 1, 8, 3, 0, 7, 4, 5, 6}

func (p *TritDigits) Bytes() int        { return len(p.data) }
func (p *TritDigits) BackingBytes() int { return cap(p.data) }
func (p *TritDigits) WorkLen4() int     { return p.layout.words }

func digit6(ids []byte) uint64 {
	var x uint64
	for j, q := range ids {
		x |= uint64(q) << (6 * j)
	}
	return x
}

func digit5(ids []byte) uint32 {
	var x uint32
	for j, q := range ids {
		x |= uint32(q) << (5 * j)
	}
	return x
}

// Put whole words first, then the separate halfword planes. Both retain
// their natural alignment even for a single row and for odd m.
func (p *TritDigits) put(i int, codes *[43]byte) {
	at := 0
	for k, pass := range p.layout.passes {
		q := codes[at : at+pass.count]
		at += pass.count
		out := p.data[p.m*pass.start+pass.stride*i:]
		if !p.layout.delta {
			for j := 0; j < pass.stride; j += 4 {
				binary.LittleEndian.PutUint32(out[j:], digit5(q[:6]))
				q = q[6:]
			}
			binary.LittleEndian.PutUint16(p.data[p.m*pass.tail+2*i:], uint16(digit5(q)))
			continue
		}
		// Reverse order keeps the previous original rank alive.
		for j := len(q) - 1; j > 0; j-- {
			step := byte(27)
			if k == 0 && j == 1 {
				step = 9
			}
			q[j] += step - q[j-1]
		}
		switch {
		case k == 0:
			// Bits 60..63 hold the pair. With the smaller table the
			// six bits below it can hold pass one's initial rank.
			v := uint64(q[0])<<60 | digit6(q[1:])
			if p.layout.small {
				v |= uint64(codes[at]) << 54
			}
			binary.LittleEndian.PutUint64(out, v)
		case !p.layout.small:
			binary.LittleEndian.PutUint64(out, digit6(q[:10])|uint64(q[10])<<60)
			binary.LittleEndian.PutUint32(out[8:], uint32(q[10]>>4)|uint32(digit6(q[11:]))<<2)
		default:
			if k == 1 {
				q = q[1:]
			}
			// Selector 5 spans two aligned streams. The 16-bit load
			// has a zero upper half, so one shifted OR joins them.
			x := uint32(q[5]>>4) | uint32(digit6(q[:5]))<<2
			y := uint16(q[6]) | uint16(q[7])<<6 | uint16(q[5])<<12
			binary.LittleEndian.PutUint32(out, x)
			binary.LittleEndian.PutUint16(p.data[p.m*pass.tail+2*i:], y)
		}
	}
}

// PackTritDigits accepts 1..4096 rows of 128 signed ternary coefficients.
// small selects a 2 KiB table budget instead of 4 KiB. delta uses 32
// retained bytes per row; ordinary absolute selectors use 30.
func PackTritDigits(a []int8, m, k int, small, delta bool) (*TritDigits, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != m*128 {
		return nil, ErrShape
	}
	layout := 0
	if small {
		layout++
	}
	if delta {
		layout += 2
	}
	l := &tritDigitLayouts[layout]
	p := &TritDigits{data: make([]byte, l.stride*m), m: m, layout: l}
	for i := range m {
		row := a[128*i : 128*i+128]
		var q [43]byte
		x, y := byte(row[0]+1), byte(row[1]+1)
		if x > 2 || y > 2 {
			return nil, ErrShape
		}
		q[0] = tritDigitRank2[3*x+y]
		for j := range 42 {
			t := row[2+3*j : 5+3*j]
			u, v, w := byte(t[0]+1), byte(t[1]+1), byte(t[2]+1)
			if u > 2 || v > 2 || w > 2 {
				return nil, ErrShape
			}
			q[j+1] = tritDigitRank3[9*u+3*v+w]
		}
		p.put(i, &q)
	}
	return p, nil
}

// Mul4 overwrites all m rows of four outputs. During earlier passes only
// the first two 32-bit words of each output row hold packed partial sums.
func (p *TritDigits) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.layout == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.nativeDigits(dst, b, w) {
		p.digitGo(dst, b, w)
	}
	return nil
}

var tritDigitSteps2 = [...]int8{-1, -1, -2, -2, 1, 2, 1, -2}
var tritDigitSteps3 = [...]int8{-2, -3, 2, 2, 3, 3, -2, -2, -1, -1, -3, -3, 1, 3, 2, -3, -1, 3, 3, 1, 2, -1, -3, -3, 1, 3}

func digitTable(w []uint32, b []int8, first, n int) int {
	base := 0
	for range n {
		pair := first == 0
		x, y := codeInput(b, first, false), codeInput(b, first+1, false)
		t := x
		d := [3]uint64{x, y}
		steps := tritDigitSteps3[:]
		if pair {
			steps = tritDigitSteps2[:]
			t = roundAdd(x, y, false)
			first += 2
		} else {
			d[2] = codeInput(b, first+2, false)
			first += 3
		}
		putRoundEntry(w, base, t)
		base++
		for _, j := range steps {
			if j > 0 {
				t = roundAdd(t, d[j-1], false)
			} else {
				t = roundAdd(t, tritMinus(d[-j-1]), false)
			}
			putRoundEntry(w, base, t)
			base++
		}
	}
	return first
}

func (p *TritDigits) get(k, i int, pass tritDigitPass, q []byte) {
	data := p.data[p.m*pass.start+pass.stride*i:]
	if !p.layout.delta {
		for j := 0; j < pass.stride; j += 4 {
			x := binary.LittleEndian.Uint32(data[j:])
			for t := range 6 {
				q[t] = byte(x>>(5*t)) & 31
			}
			q = q[6:]
		}
		y := binary.LittleEndian.Uint16(p.data[p.m*pass.tail+2*i:])
		for j := range q {
			q[j] = byte(y>>(5*j)) & 31
		}
		return
	}
	if k == 0 {
		x := binary.LittleEndian.Uint64(data)
		q[0] = byte(x >> 60)
		for j := range q[1:] {
			q[j+1] = byte(x>>(6*j)) & 63
		}
	} else if !p.layout.small {
		x := binary.LittleEndian.Uint64(data)
		for j := range 10 {
			q[j] = byte(x>>(6*j)) & 63
		}
		y := uint64(binary.LittleEndian.Uint32(data[8:]))<<4 | x>>60
		for j := range 6 {
			q[10+j] = byte(y>>(6*j)) & 63
		}
	} else {
		if k == 1 {
			q[0] = p.data[8*i+6]>>6 | (p.data[8*i+7]&15)<<2
			q = q[1:]
		}
		x := binary.LittleEndian.Uint32(data)
		y := binary.LittleEndian.Uint16(p.data[p.m*pass.tail+2*i:])
		for j := range 5 {
			q[j] = byte(x>>(2+6*j)) & 63
		}
		q[5] = byte(y>>12) | byte(x&3)<<4
		q[6], q[7] = byte(y)&63, byte(y>>6)&63
	}
}

func (p *TritDigits) digitGo(dst []int32, b []int8, w []uint32) {
	first := 0
	for k, pass := range p.layout.passes {
		first = digitTable(w, b, first, pass.count)
		for i := range p.m {
			row := dst[4*i : 4*i+4]
			var sum uint64
			if k > 0 {
				sum = uint64(uint32(row[0])) | uint64(uint32(row[1]))<<32
			}
			var q [16]byte
			p.get(k, i, pass, q[:pass.count])
			at := 0
			for j, id := range q[:pass.count] {
				sum = roundAdd(sum, roundEntry(w, at+int(id)), false)
				if p.layout.delta {
					at += int(id)
				} else if k == 0 && j == 0 {
					at += 9
				} else {
					at += 27
				}
			}
			if k+1 == len(p.layout.passes) {
				projectStore(row, sum)
			} else {
				row[0], row[1] = int32(sum), int32(sum>>32)
			}
		}
	}
}
