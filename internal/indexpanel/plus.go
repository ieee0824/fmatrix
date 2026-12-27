//go:build !armprobe || paintprobe

package indexpanel

import (
	"encoding/binary"
	"math"
)

// PlusPlan uses only unmodified columns and sums of a left column
// and a color. The first left+right entries are raw dictionary words.
// Each pair (i,c) of bytes in tree adds another word B[i]+B[c].
type PlusPlan struct {
	m, k, left, right  int
	code, tree, lookup []byte
	compact            bool
}

func (p *PlusPlan) Rows() int     { return p.m }
func (p *PlusPlan) Compact() bool { return p.compact }

// Bytes counts the retained left payload without the shape, plan
// object or separately supplied right workspace.
func (p *PlusPlan) Bytes() int { return len(p.code) + len(p.tree) + len(p.lookup) }

// Slots counts four-lane int16 words. WorkLen4 is in uint32 units.
func (p *PlusPlan) Slots() int          { return p.left + p.right + len(p.tree)/2 }
func (p *PlusPlan) WorkLen4() int       { return 2 * p.Slots() }
func (p *PlusPlan) WorkspaceBytes() int { return 8 * p.Slots() }

// PackPlus packs binary rows selecting one of up to 64 left columns,
// one of up to 56 right columns and optionally one of up to 8 colors.
// Per left column there may be at most four distinct colored (right,
// color) pairs. Repeated pairs, several colors on the same pair, and
// uncolored rows are all allowed. Each left/color sum is stored once,
// even if several different right columns use it.
//
// Full records are little-endian 16-bit words with a ten-bit absolute
// left address and a six-bit relative right index. Compact records use
// two six-bit fields. The upper field is a relative right index below
// 56, or 56 plus a local selector into the left column's four pairs.
func PackPlus(a []int8, m, k, left, right int, compact bool) (*PlusPlan, error) {
	if left < 1 || left > 64 || right < 1 || right > 56 ||
		k < left+right || k > left+right+8 || m < 1 || m > math.MaxInt32 ||
		m > math.MaxInt/4 || m > len(a)/k || len(a) != m*k {
		return nil, ErrShape
	}
	n := left + right
	size := 2 * m
	if compact {
		size = m + (m+1)/2
	}
	p := &PlusPlan{m: m, k: k, left: left, right: right, compact: compact, code: make([]byte, size)}
	// A colored pair key and an absolute sum address are both nonzero.
	var pairs [64][4]uint16
	var addr [64][8]uint16
	var tree [2 * 64 * 4]byte
	count := 0
	for row := range m {
		i, j, c, ok := paintRow(a[row*k:(row+1)*k], left, n)
		if !ok {
			return nil, ErrShape
		}
		x, y := i, j-left
		if c >= 0 {
			key := uint16(j) | uint16(c)<<8
			list := &pairs[i]
			t := 0
			for t < len(list) && list[t] != 0 && list[t] != key {
				t++
			}
			if t == len(list) {
				return nil, ErrShape
			}
			if list[t] == 0 {
				list[t] = key
				if addr[i][c-n] == 0 {
					addr[i][c-n] = uint16(n + count)
					tree[2*count], tree[2*count+1] = byte(i), byte(c)
					count++
				}
				if compact {
					if p.lookup == nil {
						p.lookup = make([]byte, 8*left)
					}
					at := 2 * (4*i + t)
					// At most 256 sums. The relative index fits a
					// byte even when the absolute address does not.
					p.lookup[at], p.lookup[at+1] = byte(int(addr[i][c-n])-n), byte(j)
				}
			}
			if compact {
				y = 56 + t
			} else {
				x = int(addr[i][c-n])
			}
		}
		if !compact {
			binary.LittleEndian.PutUint16(p.code[2*row:], uint16(x|y<<10))
			continue
		}
		v := x | y<<6
		at := row + row/2
		if row&1 == 0 {
			p.code[at], p.code[at+1] = byte(v), byte(v>>8)
		} else {
			p.code[at] |= byte(v << 4)
			p.code[at+1] = byte(v >> 4)
		}
	}
	p.tree = make([]byte, 2*count)
	copy(p.tree, tree[:2*count])
	return p, nil
}

// Mul4 multiplies by a k-by-4 matrix of signed bytes.
func (p *PlusPlan) Mul4(dst []int32, b []int8, work []uint32) error {
	return p.mulPlus(dst, b, work, true)
}

// MulGo4 uses the portable implementation even on machines with a kernel.
func (p *PlusPlan) MulGo4(dst []int32, b []int8, work []uint32) error {
	return p.mulPlus(dst, b, work, false)
}

func (p *PlusPlan) mulPlus(dst []int32, b []int8, work []uint32, native bool) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*p.k || len(work) < p.WorkLen4() {
		return ErrShape
	}
	if native && p.nativePlus(dst, b, work) {
		return nil
	}
	n := p.left + p.right
	for i := range n {
		v := (*[4]int8)(b[4*i:])
		work[2*i] = paintPack(int16(v[0]), int16(v[1]))
		work[2*i+1] = paintPack(int16(v[2]), int16(v[3]))
	}
	// Sign-extend before addition. Each sum is in [-256,254] and
	// even a complete output is in [-384,381] in each of four lanes.
	for t := 0; t < len(p.tree); t += 2 {
		i, c := 4*int(p.tree[t]), 4*int(p.tree[t+1])
		for j := range 2 {
			x, y := i+2*j, c+2*j
			work[2*n+t+j] = paintPack(int16(b[x])+int16(b[y]), int16(b[x+1])+int16(b[y+1]))
		}
	}
	code := p.code
	if !p.compact {
		for len(code) > 0 {
			v := int(binary.LittleEndian.Uint16(code))
			paintWrite(dst, work, v&1023, p.left+(v>>10))
			code, dst = code[2:], dst[4:]
		}
		return nil
	}
	for len(dst) >= 8 {
		p.plusCompactRow(dst, work, binary.LittleEndian.Uint16(code))
		p.plusCompactRow(dst[4:], work, binary.LittleEndian.Uint16(code[1:])>>4)
		code, dst = code[3:], dst[8:]
	}
	if len(dst) > 0 {
		p.plusCompactRow(dst, work, binary.LittleEndian.Uint16(code))
	}
	return nil
}

func (p *PlusPlan) plusCompactRow(dst []int32, work []uint32, code uint16) {
	i, j := int(code&63), int(code>>6&63)
	if j < 56 {
		paintWrite(dst, work, i, p.left+j)
		return
	}
	at := 2 * (4*i + j - 56)
	paintWrite(dst, work, p.left+p.right+int(p.lookup[at]), int(p.lookup[at+1]))
}
