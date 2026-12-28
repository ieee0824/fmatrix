// Package tritduo shares a single two-bit left between a one-column
// vector reader and a two-column matrix reader.
package tritduo

import "fmatrix/internal/tritvector"

var (
	ErrShape = tritvector.ErrShape
	ErrTrit  = tritvector.ErrTrit
)

// Plan stores 16-row tiles followed by at most one 8-row tile. A tail
// shorter than eight rows uses the ordinary exact-size tritvector layout.
type Plan struct {
	data     []byte
	tail     *tritvector.Plan
	m        int
	balanced bool
}

// Pack validates row-major trits and keeps 32 bytes per row.
func Pack(a []int8, m int) (*Plan, error) {
	return pack(a, m, false)
}

// PackBalanced uses exact, signed base-four prefixes. It shares the
// panel size and tail rules with Pack, but changes the tile format.
func PackBalanced(a []int8, m int) (*Plan, error) {
	return pack(a, m, true)
}

func pack(a []int8, m int, balanced bool) (*Plan, error) {
	if m < 1 || m > 4096 || len(a) != 128*m {
		return nil, ErrShape
	}
	whole := m &^ 7
	p := &Plan{data: make([]byte, 32*whole), m: m, balanced: balanced}
	if whole > 0 {
		var ok bool
		if balanced {
			ok = packSigned(p.data, a[:128*whole], whole)
		} else {
			ok = packTiles(p.data, a[:128*whole], whole)
		}
		if !ok {
			return nil, ErrTrit
		}
	}
	if whole != m {
		var err error
		p.tail, err = tritvector.Pack(a[whole*128:], m-whole, 2048)
		if err != nil {
			return nil, err
		}
	}
	return p, nil
}

func (p *Plan) Bytes() int { return 32 * p.m }
func (p *Plan) BackingBytes() int {
	n := cap(p.data)
	if p.tail != nil {
		n += p.tail.BackingBytes()
	}
	return n
}
func (p *Plan) WorkLen4() int { return 0 }

// Mul1 overwrites the m original row positions. No right workspace.
func (p *Plan) Mul1(dst []int32, b []int8) error {
	if p == nil || p.m < 1 || len(dst) != p.m || len(b) != 128 {
		return ErrShape
	}
	n := p.m &^ 7
	if n > 0 {
		if p.balanced {
			multiplySigned(dst[:n], p.data, b, n, 1)
		} else {
			multiply(dst[:n], p.data, b, n, 1)
		}
	}
	if p.tail != nil {
		return p.tail.Mul1(dst[n:], b)
	}
	return nil
}

// Mul2 accepts a row-major [128][2] right and fills [m][2].
func (p *Plan) Mul2(dst []int32, b []int8) error {
	if p == nil || p.m < 1 || len(dst) != p.m*2 || len(b) != 256 {
		return ErrShape
	}
	n := p.m &^ 7
	if n > 0 {
		if p.balanced {
			multiplySigned(dst[:2*n], p.data, b, n, 2)
		} else {
			multiply(dst[:2*n], p.data, b, n, 2)
		}
	}
	if p.tail != nil {
		return p.tail.Mul2(dst[2*n:], b)
	}
	return nil
}

func packGo(dst []byte, a []int8, m int) bool {
	for i := 0; i < m; i += 16 {
		g := min(16, m-i) / 4
		for r := range g {
			for k := range 128 {
				var v byte
				for f := range 4 {
					x := a[128*(i+r+f*g)+k]
					if x < -1 || x > 1 {
						return false
					}
					if f < 3 {
						x++
					}
					v |= byte(x&3) << uint(f*2)
				}
				dst[32*i+(k/8)*8*g+8*r+k%8] = v
			}
		}
	}
	return true
}

func mulGo(dst []int32, a []byte, b []int8, m, n int) {
	for i := 0; i < m; i += 16 {
		g := min(16, m-i) / 4
		for r := range g {
			for j := range n {
				var x, y, z, h int32
				for k := range 128 {
					v := a[32*i+(k/8)*8*g+8*r+k%8]
					c := int32(b[k*n+j])
					x += (int32(v&3) - 1) * c
					y += (int32(v>>2&3) - 1) * c
					z += (int32(v>>4&3) - 1) * c
					h += int32(int8(v)>>6) * c
				}
				at := (i+r)*n + j
				s := g * n
				dst[at], dst[at+s], dst[at+2*s], dst[at+3*s] = x, y, z, h
			}
		}
	}
}
