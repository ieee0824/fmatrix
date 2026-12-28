//go:build !armprobe || (braidprobe && openingprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
	"unsafe"
)

// BraidMode selects a one-pass binary matrix product. The three CLZ
// variants enumerate the same bits in the same order. Flat and Pipe4
// use the same four-bit tables in a different instruction schedule.
type BraidMode uint8

const (
	BraidFold32 BraidMode = iota
	BraidIssue32
	BraidCarry32
	BraidFlat4
	BraidPipe4
	BraidPipe65
	BraidPipe64
	BraidPipe67
	BraidPipe74
)

type braidLayout struct {
	w1, n1, w2, n2 int
}

func (m BraidMode) layout() braidLayout {
	switch m {
	case BraidFlat4, BraidPipe4:
		return braidLayout{4, 8, 0, 0}
	case BraidPipe65:
		return braidLayout{5, 4, 6, 2}
	case BraidPipe64:
		return braidLayout{4, 2, 6, 4}
	case BraidPipe67:
		return braidLayout{6, 3, 7, 2}
	case BraidPipe74:
		return braidLayout{4, 1, 7, 4}
	default:
		return braidLayout{}
	}
}

// Braid borrows the source. All modes validate every byte every time.
type Braid struct {
	a      []int8
	m      int
	mode   BraidMode
	layout braidLayout
}

func BindBraid(a []int8, m, k int, mode BraidMode) (*Braid, error) {
	if k != 128 || m <= 0 || m > len(a)/128 || len(a) != 128*m || mode > BraidPipe74 {
		return nil, ErrShape
	}
	return &Braid{a, m, mode, mode.layout()}, nil
}

func (p *Braid) Bytes() int { return len(p.a) }

func (p *Braid) WorkLen4() int {
	if p.mode <= BraidCarry32 {
		return 128
	}
	l := p.layout
	return (8 * l.n1 << l.w1) + (8 * l.n2 << l.w2)
}

func (p *Braid) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	check, ok := p.nativeBraid(dst, b, w)
	if !ok {
		raw := unsafe.Slice((*byte)(unsafe.Pointer(&p.a[0])), len(p.a))
		if p.mode <= BraidCarry32 {
			check = braidSparse(dst, raw, b, w)
		} else {
			check = p.braidTables(dst, raw, b, w)
		}
	}
	if check&0xfefefefe != 0 {
		return ErrShape
	}
	return nil
}

// A 32-bit word contains four one-byte inputs. Column 4*j+u goes
// into bit j of byte u, hence the reverse rank in the reordered RHS.
func braidSparse(dst []int32, raw []byte, b []int8, w []uint32) uint32 {
	var check uint32
	rhs := unsafe.Slice((*byte)(unsafe.Pointer(&b[0])), 512)
	for g := 0; g < 128; g += 32 {
		for j := range 8 {
			for u := range 4 {
				w[g+31-8*u-j] = binary.LittleEndian.Uint32(rhs[4*(g+4*j+u):])
			}
		}
	}
	for offset := 0; offset < len(dst); offset += 4 {
		var sum [4]int32
		for g := 0; g < 128; g += 32 {
			var mask uint32
			for j := range 8 {
				word := binary.LittleEndian.Uint32(raw)
				raw = raw[4:]
				check |= word
				mask |= word << j
			}
			for mask != 0 {
				index := bits.LeadingZeros32(mask)
				y := w[g+index]
				for u := range 4 {
					sum[u] += int32(int8(y >> (8 * u)))
				}
				mask &^= 0x80000000 >> index
			}
		}
		copy(dst[offset:], sum[:])
	}
	return check
}

func (p *Braid) braidTables(dst []int32, raw []byte, b []int8, w []uint32) uint32 {
	l := p.layout
	groups := l.n1 + l.n2
	at, base := 0, 0
	for g := range groups {
		width := l.w1
		if g >= l.n1 {
			width = l.w2
		}
		q := 1 << width
		for u := range 4 {
			var deltas [7]uint64
			for j := range width {
				deltas[j] = codeInput(b, base+4*j+u, false)
			}
			roundBlockGo(w[2*at:], 0, deltas[:width], false)
			if u&1 != 0 {
				for j := range q / 2 {
					a, c := at+j, at+q-1-j
					x, y := roundEntry(w, a), roundEntry(w, c)
					putRoundEntry(w, a, y)
					putRoundEntry(w, c, x)
				}
			}
			at += q
		}
		base += 4 * width
	}
	var check uint32
	for i := range p.m {
		var sum uint64
		at = 0
		for g := range groups {
			width := l.w1
			if g >= l.n1 {
				width = l.w2
			}
			var v uint32
			for j := range width {
				x := binary.LittleEndian.Uint32(raw)
				raw = raw[4:]
				v |= x << j
				check |= x
			}
			mask := 2<<width - 1
			for pair := range 2 {
				x := int(v >> (16 * pair))
				sum = roundAdd(sum, roundEntry(w, at+(mask&x)), false)
				sum = roundAdd(sum, roundEntry(w, at+(mask&^(x>>8))), false)
				at += mask + 1
			}
		}
		projectStore(dst[4*i:], sum)
	}
	return check
}
