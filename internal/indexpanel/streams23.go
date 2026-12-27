//go:build !armprobe || (paintprobe && zerofastprobe && rows23probe && streams23probe)

package indexpanel

import "fmatrix/internal/rowbits"

// Stream23Mode selects a representation of ordered 128-column binary
// matrices. The first five cost exactly the same number of bytes. The
// last four use only Go, even when the ARM kernels are enabled.
type Stream23Mode uint8

const (
	Stream23Flag   Stream23Mode = iota // mark the first byte, predicated
	Stream23Branch                     // same data, branch instead of predication
	Stream23Swap                       // reverse the mandatory pair to announce a third
	Stream23Inline                     // four pairs then zero to four extras
	Stream23Byte                       // same layout as Rows23Split, read pairs as bytes
	Stream23GoRaw
	Stream23GoOrbit
	Stream23GoFold4
	Stream23GoFold8
)

type Stream23Plan struct {
	code []byte
	m    int
	mode Stream23Mode
}

func (p *Stream23Plan) Bytes() int  { return len(p.code) }
func (*Stream23Plan) WorkLen4() int { return 0 }

// All incomplete groups store literal triples, so that the ARM loops and
// the Go fallback have a common stopping address without an offset array.
func PackStream23(a []int8, m, k int, mode Stream23Mode) (*Stream23Plan, error) {
	if k != 128 || m < 1 || len(a)%128 != 0 || len(a)/128 != m || mode > Stream23GoFold8 {
		return nil, ErrShape
	}
	p := &Stream23Plan{m: m, mode: mode}
	if mode >= Stream23Byte && mode <= Stream23GoOrbit {
		kind := [...]Rows23Mode{Rows23Split, Rows23Raw, Rows23Orbit}[mode-Stream23Byte]
		ref, err := PackRows23(a, m, k, kind)
		if err != nil {
			return nil, err
		}
		p.code = ref.code
		return p, nil
	}
	size := 4
	if mode == Stream23GoFold8 {
		size = 8
	}
	full := m - m%size
	n := 3 * (m - full)
	for i := 0; i < full; i += size {
		t := 0
		for j := i; j < i+size; j++ {
			r, ok := read23(a[128*j : 128*(j+1)])
			if !ok {
				return nil, ErrShape
			}
			if r[2] != 0 {
				t++
			}
		}
		switch mode {
		case Stream23GoFold4:
			n += [...]int{7, 8, 9, 9, 10}[t]
		case Stream23GoFold8:
			n += [...]int{14, 15, 16, 16, 17, 18, 18, 19, 19}[t]
		default:
			n += 8 + t
		}
	}
	p.code = make([]byte, n)
	at := 0
	for i := 0; i < full; i += size {
		var rows [8][3]byte
		for j := range size {
			rows[j], _ = read23(a[128*(i+j) : 128*(i+j+1)])
		}
		switch mode {
		case Stream23GoFold4:
			s, v := rowbits.Encode4([4][3]byte(rows[:4]))
			if v == 0 {
				return nil, ErrShape
			}
			at += copy(p.code[at:], s[:v])
		case Stream23GoFold8:
			s, v := rowbits.Encode8(rows)
			if v == 0 {
				return nil, ErrShape
			}
			at += copy(p.code[at:], s[:v])
		case Stream23Inline:
			base := at
			at += 8
			for j, r := range rows[:4] {
				x := r[0]
				if r[2] != 0 {
					x |= 128
					p.code[at] = r[2]
					at++
				}
				p.code[base+2*j], p.code[base+2*j+1] = x, r[1]
			}
		default:
			for _, r := range rows[:4] {
				if r[2] == 0 {
					p.code[at], p.code[at+1] = r[0], r[1]
					at += 2
				} else {
					x, y := r[0]|128, r[1]
					if mode == Stream23Swap {
						x, y = r[1], r[0]
					}
					p.code[at], p.code[at+1], p.code[at+2] = x, y, r[2]
					at += 3
				}
			}
		}
	}
	for i := full; i < m; i++ {
		r, ok := read23(a[128*i : 128*(i+1)])
		if !ok {
			return nil, ErrShape
		}
		at += copy(p.code[at:], r[:])
	}
	if at != n {
		return nil, ErrShape
	}
	return p, nil
}

func (p *Stream23Plan) Mul4(dst []int32, b []int8, _ []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 {
		return ErrShape
	}
	i := 0
	if p.mode <= Stream23Byte {
		i = p.stream23Native(dst, b)
		if i == p.m {
			return nil
		}
	}
	if p.mode >= Stream23Byte && p.mode <= Stream23GoOrbit {
		ref := Rows23Plan{code: p.code, m: p.m, width: 3, mode: [...]Rows23Mode{Rows23Split, Rows23Raw, Rows23Orbit}[p.mode-Stream23Byte]}
		return ref.rows23Rest(dst, b, i)
	}
	at := 0
	switch {
	case i != 0:
		at = len(p.code) - 3*(p.m-i)
	case p.mode == Stream23GoFold4:
		for ; i+4 <= p.m; i += 4 {
			rows, v := rowbits.Decode4(p.code[at:])
			if v == 0 {
				return ErrShape
			}
			for j, r := range rows {
				pickSum(dst[4*(i+j):], b, int(r[0]), int(r[1]), int(r[2]))
			}
			at += v
		}
	case p.mode == Stream23GoFold8:
		for ; i+8 <= p.m; i += 8 {
			rows, v := rowbits.Decode8(p.code[at:])
			if v == 0 {
				return ErrShape
			}
			for j, r := range rows {
				pickSum(dst[4*(i+j):], b, int(r[0]), int(r[1]), int(r[2]))
			}
			at += v
		}
	case p.mode == Stream23Inline:
		for ; i+4 <= p.m; i += 4 {
			base := at
			at += 8
			for j := range 4 {
				x, y, z := p.code[base+2*j], p.code[base+2*j+1], byte(0)
				if x >= 128 {
					z = p.code[at]
					at++
				}
				pickSum(dst[4*(i+j):], b, int(x&127), int(y), int(z))
			}
		}
	default:
		for ; i < p.m-p.m%4; i++ {
			x, y, z := p.code[at], p.code[at+1], byte(0)
			at += 2
			// Marked sorted pairs and reversed triples both have x>y.
			// Only the two sorted forms need x's upper bit cleared.
			if x > y {
				z = p.code[at]
				at++
			}
			pickSum(dst[4*i:], b, int(x&127), int(y), int(z))
		}
	}
	for ; i < p.m; i++ {
		pickSum(dst[4*i:], b, int(p.code[at]), int(p.code[at+1]), int(p.code[at+2]))
		at += 3
	}
	if at != len(p.code) {
		return ErrShape
	}
	return nil
}
