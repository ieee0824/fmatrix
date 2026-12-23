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
	panel           int
	banded          bool
	data            []byte
	sums            []int16
	limits          []budget
	levels          []byte
	winner          []int32
	next            []uint16
}

func valid(size, r, c int) bool { return r > 0 && c > 0 && r <= math.MaxInt32/c && size == r*c }

// Pack accepts two's-complement signed digits. For w=1 these are -1 and 0.
func Pack(a []int8, m, k, w int) (*Planes, error) {
	return PackPanel(a, m, k, w, PanelLen(w), false)
}

// Preflight all retained arrays, even when a short last panel has
// more padding than input. Avoid any allocation before a size error.
func packedStride(size, m, k, w, q int, centered bool, perPanel int) (int, error) {
	if w != 1 && w != 2 && w != 4 {
		return 0, ErrWidth
	}
	if q <= 0 || q%8 != 0 || q > PanelLen(w) {
		return 0, ErrLayout
	}
	if !valid(size, m, k) {
		return 0, ErrShape
	}
	if k > math.MaxInt32>>(w+6) {
		return 0, ErrRange
	}
	stride := (k + 7) / 8 * w
	if m > math.MaxInt32/stride {
		return 0, ErrShape
	}
	if centered {
		panels := (k + q - 1) / q
		if int64(m)*int64(stride)+(int64(m)*2+int64(perPanel))*int64(panels) > math.MaxInt32 {
			return 0, ErrShape
		}
	}
	return stride, nil
}

// PackPanel limits the live lookup table to one panel of up to q
// inner positions. Banded storage keeps the parts used together
// consecutive without padding the last panel to q.
func PackPanel(a []int8, m, k, w, q int, banded bool) (*Planes, error) {
	stride, err := packedStride(len(a), m, k, w, q, false, 0)
	if err != nil {
		return nil, err
	}
	l := &Planes{m: m, k: k, w: w, stride: stride, panel: q, banded: banded, data: make([]byte, m*stride)}
	bias := 1 << (w - 1)
	block := k
	if banded {
		block = q
	}
	offset := 0
	for start := 0; start < k; start += block {
		end := min(start+block, k)
		for i := range m {
			src := a[i*k+start : i*k+end]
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
				copy(l.data[offset:offset+w], v[:w])
				offset += w
				src = src[g:]
			}
		}
	}
	return l, nil
}

func (l *Planes) Bytes() int {
	return len(l.data) + 2*len(l.sums) + 4*len(l.limits) + len(l.levels) + 4*len(l.winner) + 2*len(l.next)
}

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
