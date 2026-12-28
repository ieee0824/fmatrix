//go:build !armprobe || (escapeprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// TritEscape retains signed one-byte column IDs for short rows. A dense
// exception is a 256-bit set indexed by the very same signed IDs.
type TritEscape struct {
	data []byte
	m    int
}

func (p *TritEscape) Bytes() int        { return len(p.data) }
func (p *TritEscape) BackingBytes() int { return cap(p.data) }
func (p *TritEscape) WorkLen4() int     { return 512 }

// PackTritEscape accepts either no hints or one LE uint16 per row. A nonzero
// hint proposes an earlier output at that distance. It is chosen only if
// the signed difference costs fewer IDs and fits in one 32-byte record.
func PackTritEscape(a []int8, m, k int, hints []byte) (*TritEscape, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m ||
		len(hints) != 0 && len(hints) != 2*m {
		return nil, ErrShape
	}
	total := tritEscapePack(nil, a, m, hints)
	if total < m || total > 32*m {
		return nil, ErrShape
	}
	p := &TritEscape{data: make([]byte, total), m: m}
	if tritEscapePack(p.data, a, m, hints) != total {
		return nil, ErrShape
	}
	return p, nil
}

// Return the number of IDs and the selected distance. A negative length
// rejects an invalid trit or distance, including in an unused proposal.
func tritEscapeChoose(a []int8, i, d int) (int, int) {
	row := a[128*i : 128*i+128]
	n, diff := 0, 0
	if d == 0 {
		for _, v := range row {
			if uint8(v+1) > 2 {
				return -1, 0
			}
			n += int(uint8(v) & 1)
		}
		return n, 0
	}
	if d > i || d > 256 {
		return -1, 0
	}
	prev := a[128*(i-d) : 128*(i-d)+128]
	for j, v := range row {
		if uint8(v+1) > 2 {
			return -1, 0
		}
		n += int(uint8(v) & 1)
		x := int(v - prev[j])
		if x < 0 {
			x = -x
		}
		diff += x
	}
	if diff < n && diff <= 30 {
		return diff, d
	}
	return n, 0
}

// With dst nil, verify and size the input. Otherwise a short record consumes
// only the high cursor. An exception takes 28 aligned bytes at the low end
// and four at the high end. The latter include the self-identifying byte.
func tritEscapePack(dst []byte, a []int8, m int, hints []byte) int {
	lo, hi := 0, len(dst)
	for i := range m {
		d := 0
		if len(hints) != 0 {
			d = int(binary.LittleEndian.Uint16(hints[2*i:]))
		}
		t, d := tritEscapeChoose(a, i, d)
		if t < 0 {
			return -1
		}
		n := min(32, 1+t)
		if d != 0 {
			n++
		}
		if dst == nil {
			lo += n
			continue
		}
		if hi-lo < n {
			return -1
		}
		row := a[128*i : 128*i+128]
		if t > 31 {
			hi -= 4
			for g := range 8 {
				var mask uint32
				for j, v := range row[16*g : 16*g+16] {
					sign := int(uint8(v) >> 7)
					mask |= uint32(uint8(v)&1) << (31 - 2*j - sign)
				}
				if g == 0 {
					binary.LittleEndian.PutUint32(dst[hi:], mask)
				} else {
					binary.LittleEndian.PutUint32(dst[lo:], mask)
					lo += 4
				}
			}
			continue
		}
		hi--
		if d == 0 {
			dst[hi] = byte(223 - t)
		} else {
			dst[hi] = byte(255 - t)
			if t == 0 {
				dst[hi] = 224 // Z survives the backward load for a direct copy
			}
			hi--
			dst[hi] = byte(d - 1)
		}
		if t == 0 {
			continue
		}
		var prev []int8
		if d != 0 {
			prev = a[128*(i-d) : 128*(i-d)+128]
		}
		for j, x := range row {
			if d != 0 {
				x -= prev[j]
			}
			if x == 0 {
				continue
			}
			id := byte(j<<1) | uint8(x)>>7
			hi--
			dst[hi] = id
			if x == 2 || x == -2 {
				hi--
				dst[hi] = id
			}
		}
	}
	if dst == nil {
		return lo
	}
	if lo != hi {
		return -1
	}
	return len(dst)
}

// Mul4 writes all rows in input order, permitting a reference only to an
// already completed row. The signed right table takes exactly 2 KiB.
func (p *TritEscape) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || p.m > 4096 || len(p.data) < p.m || len(p.data) > 32*p.m ||
		len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.nativeEscape(dst, b, w) {
		p.escapeGo(dst, b, w)
	}
	return nil
}

func (p *TritEscape) escapeGo(dst []int32, b []int8, w []uint32) {
	for j := range 128 {
		x := codeInput(b, j, false)
		putRoundEntry(w, 2*j, x)
		putRoundEntry(w, 2*j+1, tritMinus(x))
	}
	lo, hi := 0, len(p.data)
	for i := range p.m {
		tag := int(p.data[hi-1])
		var sum uint64
		if tag < 192 {
			hi -= 4
			for g := range 8 {
				at := hi
				if g != 0 {
					at = lo
					lo += 4
				}
				v := binary.LittleEndian.Uint32(p.data[at:])
				for v != 0 {
					j := bits.LeadingZeros32(v)
					sum = roundAdd(sum, roundEntry(w, 32*g+j), false)
					v &^= uint32(1) << (31 - j)
				}
			}
		} else {
			hi--
			t := 223 - tag
			if tag >= 224 {
				t = 255 - tag
				if tag == 224 {
					t = 0
				}
				hi--
				parent := i - 1 - int(p.data[hi])
				for k := range 4 {
					sum |= uint64(uint16(dst[4*parent+k])) << (16 * k)
				}
			}
			for range t {
				hi--
				sum = roundAdd(sum, roundEntry(w, int(p.data[hi])), false)
			}
		}
		projectStore(dst[4*i:], sum)
	}
	if lo != hi {
		panic("ternary escape framing")
	}
}
