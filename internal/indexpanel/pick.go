//go:build !armprobe || paintprobe

package indexpanel

import (
	"encoding/binary"
	"math"
	"math/bits"
)

// PickPlan stores one position from each of two consecutive groups and
// optionally one position from the remaining columns. Row order, including
// duplicates, is preserved. The shape and choice of format are external.
type PickPlan struct {
	m, k         int
	left, right  int // left == 0 denotes the three-byte format
	lbits, rbits uint
	code         []byte
}

// PackPick accepts rows [one of left | one of right | zero or one colour].
// Byte rows hold three absolute column IDs. Zero in the third byte denotes
// no colour, since a colour can never occupy the first column.
//
// Packed rows hold a little-endian uint16 with zero-based left and right
// IDs and a one-based colour ID (zero means absent), in that order from
// low to high. Prefer the 6/6/4 layout and otherwise use the smallest
// individual fields. Every legal row of the supplied shape must fit.
func PackPick(a []int8, m, k, left, right int, packed bool) (*PickPlan, error) {
	if m < 1 || m > math.MaxInt32 || m > math.MaxInt/4 ||
		k < 2 || k > 128 || left < 1 || left >= k || right < 1 || right > k-left ||
		len(a)%k != 0 || len(a)/k != m {
		return nil, ErrShape
	}
	p := &PickPlan{m: m, k: k}
	end := left + right
	stride := 3
	if packed {
		lb, rb := bits.Len(uint(left-1)), bits.Len(uint(right-1))
		cb := bits.Len(uint(k - end))
		if lb+rb+cb > 16 {
			return nil, ErrShape
		}
		if lb <= 6 && rb <= 6 && cb <= 4 {
			lb, rb = 6, 6
		}
		p.left, p.right = left, right
		p.lbits, p.rbits = uint(lb), uint(rb)
		stride = 2
	}
	p.code = make([]byte, stride*m)
	for i := range m {
		l, r, c, ok := paintRow(a[i*k:(i+1)*k], left, end)
		if !ok {
			return nil, ErrShape
		}
		if !packed {
			p.code[3*i], p.code[3*i+1], p.code[3*i+2] = byte(l), byte(r), byte(max(0, c))
			continue
		}
		w := uint16(l) | uint16(r-left)<<p.lbits
		if c >= 0 {
			w |= uint16(c-end+1) << (p.lbits + p.rbits)
		}
		binary.LittleEndian.PutUint16(p.code[2*i:], w)
	}
	return p, nil
}

func (p *PickPlan) Bytes() int    { return len(p.code) }
func (p *PickPlan) WorkLen4() int { return 0 }

func (p *PickPlan) fitsPick(dst []int32, b []int8) bool {
	return p != nil && p.m > 0 && len(dst)%4 == 0 && len(dst)/4 == p.m && len(b) == 4*p.k
}

// Mul4 overwrites dst with four signed sums per row. No workspace is used.
func (p *PickPlan) Mul4(dst []int32, b []int8, _ []uint32) error {
	if !p.fitsPick(dst, b) {
		return ErrShape
	}
	if n := p.pickNative(dst, b); n < p.m {
		p.pickGo(dst, b, n)
	}
	return nil
}

// MulGo4 uses the portable scan even on systems with a native kernel.
func (p *PickPlan) MulGo4(dst []int32, b []int8, _ []uint32) error {
	if !p.fitsPick(dst, b) {
		return ErrShape
	}
	p.pickGo(dst, b, 0)
	return nil
}

func (p *PickPlan) pickGo(dst []int32, b []int8, start int) {
	if p.left == 0 {
		for i := start; i < p.m; i++ {
			j := 3 * i
			pickSum(dst[4*i:], b, int(p.code[j]), int(p.code[j+1]), int(p.code[j+2]))
		}
		return
	}
	lm := (1 << p.lbits) - 1
	rm := (1 << p.rbits) - 1
	for i := start; i < p.m; i++ {
		w := int(binary.LittleEndian.Uint16(p.code[2*i:]))
		x, y, z := w&lm, p.left+((w>>p.lbits)&rm), w>>(p.lbits+p.rbits)
		if z != 0 {
			z += p.left + p.right - 1
		}
		pickSum(dst[4*i:], b, x, y, z)
	}
}

func pickSum(dst []int32, b []int8, x, y, z int) {
	l := (*[4]int8)(b[4*x:])
	r := (*[4]int8)(b[4*y:])
	var c [4]int8
	if z != 0 {
		c = [4]int8(b[4*z : 4*z+4])
	}
	// Even three equal extrema only reach -384 or 381.
	out := (*[4]int32)(dst)
	out[0] = int32(int16(l[0]) + int16(r[0]) + int16(c[0]))
	out[1] = int32(int16(l[1]) + int16(r[1]) + int16(c[1]))
	out[2] = int32(int16(l[2]) + int16(r[2]) + int16(c[2]))
	out[3] = int32(int16(l[3]) + int16(r[3]) + int16(c[3]))
}
