// Package tritlane multiplies a 2-bit ternary panel with one signed column.
// It defers the shifts of packed coefficients until after the dot products.
package tritlane

import "errors"

var (
	ErrShape = errors.New("tritlane: invalid panel shape")
	ErrTrit  = errors.New("tritlane: coefficient outside {-1,0,1}")
)

// Plan is immutable. Every four rows, each 16-byte vector carries four
// consecutive columns from each row and three further groups at stride 32.
type Plan struct {
	data []byte
}

// Pack accepts a row-major m×128 panel with 1..4096 rows.
func Pack(a []int8, m int) (*Plan, error) {
	if m < 1 || m > 4096 || len(a) != 128*m {
		return nil, ErrShape
	}
	data := make([]byte, 32*m)
	if !packRows(data, a, m) {
		return nil, ErrTrit
	}
	return &Plan{data: data}, nil
}

func (p *Plan) Bytes() int        { return len(p.data) }
func (p *Plan) BackingBytes() int { return cap(p.data) }
func (p *Plan) WorkLen4() int     { return 0 }

// Mul1 overwrites m int32 entries with the exact product. b must have
// length 128. No temporary panel, lookup table or heap storage is needed.
func (p *Plan) Mul1(dst []int32, b []int8) error {
	if p == nil || len(p.data) == 0 || len(dst) != len(p.data)/32 || len(b) != 128 {
		return ErrShape
	}
	multiply(dst, p.data, b, len(dst))
	return nil
}

// Mul1Dup is a matched alternative. It explicitly broadcasts each
// selected B lane before an ordinary vector SDOT. Layout is unchanged.
func (p *Plan) Mul1Dup(dst []int32, b []int8) error {
	if p == nil || len(p.data) == 0 || len(dst) != len(p.data)/32 || len(b) != 128 {
		return ErrShape
	}
	multiplyDup(dst, p.data, b, len(dst))
	return nil
}

// Use powers of two only, so a three-row tail is a pair plus a single.
func height(m int) int {
	if m >= 4 {
		return 4
	}
	return min(m, 2)
}

func packGo(dst []byte, a []int8, m int) bool {
	for i := 0; i < m; {
		n := height(m - i)
		for r := range n {
			row := a[128*(i+r):][:128]
			for t := range 32 {
				x, y, z, h := row[t], row[t+32], row[t+64], row[t+96]
				if uint8(x+1) > 2 || uint8(y+1) > 2 || uint8(z+1) > 2 || uint8(h+1) > 2 {
					return false
				}
				dst[32*i+t/4*(4*n)+4*r+t%4] = byte(x+1) | byte(y+1)<<2 | byte(z+1)<<4 | byte(h)<<6
			}
		}
		i += n
	}
	return true
}

func mulGo(dst []int32, a []byte, b []int8, m int) {
	for i := 0; i < m; {
		n := height(m - i)
		for r := range n {
			var sum int32
			for t := range 32 {
				v := a[32*i+t/4*(4*n)+4*r+t%4]
				sum += (int32(v&3) - 1) * int32(b[t])
				sum += (int32((v>>2)&3) - 1) * int32(b[t+32])
				sum += (int32((v>>4)&3) - 1) * int32(b[t+64])
				sum += int32(int8(v)>>6) * int32(b[t+96])
			}
			dst[i+r] = sum
		}
		i += n
	}
}
