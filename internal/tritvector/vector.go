// Package tritvector multiplies a reusable m×128 ternary panel by an
// int8 [128][4] right. Coefficients occupy exactly two bits apiece.
package tritvector

import "errors"

var (
	ErrShape = errors.New("tritvector: invalid panel shape or table budget")
	ErrTrit  = errors.New("tritvector: coefficient outside {-1,0,1}")
)

// Plan owns its bit stream. It is immutable after a successful Pack.
type Plan struct {
	data []byte
}

// Pack accepts a row-major ternary matrix, 1..4096 rows, and a right
// workspace budget of 2048 or 4096 bytes. Neither budget needs a table.
func Pack(a []int8, m, tableBytes int) (*Plan, error) {
	if m < 1 || m > 4096 || len(a) != 128*m || (tableBytes != 2048 && tableBytes != 4096) {
		return nil, ErrShape
	}
	data := make([]byte, 32*m)
	if !pack(data, a, m) {
		return nil, ErrTrit
	}
	return &Plan{data: data}, nil
}

func (p *Plan) Bytes() int        { return len(p.data) }
func (p *Plan) BackingBytes() int { return cap(p.data) }
func (p *Plan) WorkLen4() int     { return 0 }

// Mul4 overwrites the row-major int32 output. No heap allocation or
// temporary right panel is required. A nil workspace is valid.
func (p *Plan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.data) == 0 || len(dst) != len(p.data)/8 || len(b) != 512 {
		return ErrShape
	}
	mul(dst, p.data, b, len(p.data)/32)
	return nil
}

// One bit stream is shared by all implementations. Two rows interleave
// at eight-byte boundaries. A final unpaired row takes only 32 bytes.
func packGo(dst []byte, a []int8, m int) bool {
	for i := 0; i < m; i += 2 {
		n := min(2, m-i)
		for h := range 2 {
			for s := range 16 {
				for r := range n {
					var x byte
					for q := range 4 {
						v := a[(i+r)*128+64*h+16*q+s]
						if v < -1 || v > 1 {
							return false
						}
						x = x<<2 | (byte(v) & 3)
					}
					dst[32*i+16*n*h+8*n*(s/8)+8*r+s%8] = x
				}
			}
		}
	}
	return true
}

func mulGo(dst []int32, data []byte, b []int8, m int) {
	for i := 0; i < m; i += 2 {
		n := min(2, m-i)
		for r := range n {
			var out [4]int32
			for h := range 2 {
				for s := range 16 {
					x := data[32*i+16*n*h+8*n*(s/8)+8*r+s%8]
					for q := range 4 {
						v := int32(int8(x) >> 6)
						x <<= 2
						k := (64*h + 16*q + s) * 4
						for j := range 4 {
							out[j] += v * int32(b[k+j])
						}
					}
				}
			}
			copy(dst[4*(i+r):], out[:])
		}
	}
}
