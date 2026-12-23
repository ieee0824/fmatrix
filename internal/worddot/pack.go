// Package worddot experiments with exact short integer inner products.
// It has no assembly, CPU-specific dispatch or shared mutable tables.
package worddot

import (
	"errors"
	"math"
)

var (
	ErrShape  = errors.New("worddot: invalid dimensions, input or output length")
	ErrWidth  = errors.New("worddot: expected 1, 2 or 4 signed bits")
	ErrRange  = errors.New("worddot: cannot guarantee an int32 output")
	ErrValue  = errors.New("worddot: left operand outside signed width")
	ErrLayout = errors.New("worddot: invalid table shape or workspace")
)

// Planes stores w bytes for every eight original values on a row.
// The last byte of each plane is zero-padded, never sign-extended.
type Planes struct {
	m, k, w, stride int
	data            []byte
}

func valid(size, r, c int) bool { return r > 0 && c > 0 && r <= math.MaxInt32/c && size == r*c }

// Pack accepts two's-complement signed digits. For w=1 these are -1 and 0.
func Pack(a []int8, m, k, w int) (*Planes, error) {
	if w != 1 && w != 2 && w != 4 {
		return nil, ErrWidth
	}
	if !valid(len(a), m, k) {
		return nil, ErrShape
	}
	if k > math.MaxInt32>>(w+6) {
		return nil, ErrRange
	}
	stride := (k + 7) / 8 * w
	if m > math.MaxInt32/stride {
		return nil, ErrShape
	}
	l := &Planes{m, k, w, stride, make([]byte, m*stride)}
	bias := 1 << (w - 1)
	for i := range m {
		src := a[i*k : (i+1)*k]
		row := l.data[i*stride : (i+1)*stride]
		for len(src) > 0 {
			g := min(len(src), 8)
			var v [4]byte
			for t, x := range src[:g] {
				if int(x) < -bias || int(x) >= bias {
					return nil, ErrValue
				}
				for b := range w {
					v[b] |= ((byte(x) >> b) & 1) << t
				}
			}
			copy(row[:w], v[:w])
			row = row[w:]
			src = src[g:]
		}
	}
	return l, nil
}

func (l *Planes) Bytes() int { return len(l.data) }

// PanelLen is the proven length for a pair of full-range byte columns.
// The last panel is allowed to be shorter.
func PanelLen(w int) int {
	if w != 1 && w != 2 && w != 4 {
		return 0
	}
	return 512 >> w
}

// A word represents x0 + (x1 << 16) in the uint32 ring. A negative
// low component must affect the high half, even when x1 is zero.
func pair(x0, x1 int8) uint32 { return uint32(x0) + (uint32(x1) << 16) }

func split(p uint32) (int32, int32) {
	t := p + 0x7f007f00
	return int32(t&65535) - 32512, int32(t>>16) - 32512
}
