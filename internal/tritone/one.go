// Package tritone multiplies a reusable ternary m-by-128 panel by a
// single signed int8 column. It retains 24 bytes per row if there are
// no zeros in the panel, and 32 otherwise. Both use a 2 KiB table.
package tritone

import (
	"encoding/binary"
	"errors"
)

var (
	ErrShape = errors.New("tritone: invalid shape or workspace")
	ErrTrit  = errors.New("tritone: coefficient outside {-1,0,1}")
)

// Plan owns the compressed left panel. Its data do not depend on the right.
type Plan struct {
	data  []byte
	signs bool
}

// Pack accepts 1..4096 rows of 128 coefficients in row-major order.
func Pack(a []int8, m int) (*Plan, error) {
	if m < 1 || m > 4096 || len(a) != 128*m {
		return nil, ErrShape
	}
	signs := true
	for _, x := range a {
		if uint8(x+1) > 2 {
			return nil, ErrTrit
		}
		if x == 0 {
			signs = false
		}
	}
	if signs {
		p := &Plan{data: make([]byte, 24*m), signs: true}
		packSigns(p.data, a)
		return p, nil
	}
	p := &Plan{data: make([]byte, 32*m)}
	packTrits(p.data, a)
	return p, nil
}

func (p *Plan) Bytes() int        { return len(p.data) }
func (p *Plan) BackingBytes() int { return cap(p.data) }
func (p *Plan) WorkLen1() int     { return 512 }
func (p *Plan) Signs() bool       { return p.signs }

// The balanced ternary number x+3y+9z indexes the low or high half of
// [0,X,Y,X+Y,X-Y,Z,Z+X,Z-X,Z+Y,Z-Y,Z+X+Y,Z-X-Y,Z+X-Y,Z-X+Y].
// The high half holds the negated value. Zero always uses the low half.
var code = [27]byte{21, 17, 27, 13, 11, 15, 25, 19, 23, 7, 5, 8, 3, 0, 2, 9, 4, 6, 22, 18, 24, 14, 10, 12, 26, 16, 20}

func packTrits(dst []byte, a []int8) {
	for i := range len(a) / 8 {
		x := (*[8]int8)(a[8*i:])
		u := code[13+x[0]+3*x[1]+9*x[2]]
		v := code[13+x[3]+3*x[4]+9*x[5]]
		w := code[13+x[6]+3*x[7]]
		if w != 0 {
			w += 26
		}
		// Center each bank at halfword 28. The first offset is
		// subtracted, the others added. The last group borrows zero.
		word := uint16(28-u) | uint16(v)<<5 | uint16(w)<<10
		binary.LittleEndian.PutUint16(dst[2*i:], word)
	}
}

// A group of 32 signs uses two 6-bit and four 5-bit subset masks.
// Each encoded byte includes the group's displacement within a 256 B
// bank, and the factor of two needed to address a halfword.
func packSigns(dst []byte, a []int8) {
	for i := range len(a) / 32 {
		j := 32 * i
		for g := range 6 {
			width, offset := 5, (g-2)*64
			if g < 2 {
				width, offset = 6, 128*g
			}
			key := offset
			for k := range width {
				key |= int(uint8(a[j+k]+1)) << k
			}
			dst[6*i+g] = byte(key)
			j += width
		}
	}
}

// Mul1 overwrites m int32 outputs. Use disjoint right, result and scratch
// slices. The workspace length is measured in uint32 words. No alignment
// beyond that of the element types is required of the caller.
func (p *Plan) Mul1(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(dst) < 1 || len(dst) > 4096 || len(b) != 128 || len(w) < p.WorkLen1() {
		return ErrShape
	}
	stride := 32
	if p.signs {
		stride = 24
	}
	if len(p.data) != stride*len(dst) {
		return ErrShape
	}
	if !native(p, dst, b, w) {
		mulGo(p, dst, b, w)
	}
	return nil
}

func packed(x, y int32) uint32 {
	return uint32(uint16(x)) | uint32(uint16(y))<<16
}

func halves(w []uint32, j int) int32 {
	return int32(int16(w[j>>1] >> ((j & 1) * 16)))
}

func trio(w []uint32, r []int8) {
	x, y, z := int32(r[0]), int32(r[1]), int32(r[2])
	for j, v := range [14]int32{0, x, y, x + y, x - y, z, z + x, z - x, z + y, z - y, z + x + y, z - x - y, z + x - y, z - x + y} {
		w[j] = packed(v, -v)
	}
}

func buildTritsGo(w []uint32, b []int8) {
	for i := range 16 {
		block := w[32*i : 32*i+32]
		trio(block, b[8*i:])
		trio(block[14:], b[8*i+3:])
		x, y := int32(b[8*i+6]), int32(b[8*i+7])
		for j, v := range [4]int32{x, y, x + y, x - y} {
			block[28+j] = packed(v, -v)
		}
	}
}

func scanTritsGo(dst []int32, a []byte, w []uint32) {
	for i := range dst {
		var sum int32
		for g := range 16 {
			x := int(binary.LittleEndian.Uint16(a[32*i+2*g:]))
			base := 64*g + 28
			sum += halves(w, base-(x&31)) + halves(w, base+((x>>5)&31)) + halves(w, base+(x>>10))
		}
		dst[i] = sum
	}
}

func buildSignsGo(w []uint32, b []int8) int32 {
	var total int32
	pos, col := 0, 0
	for g := range 24 {
		width := 5
		if g%6 < 2 {
			width = 6
		}
		w[pos] = packed(0, int32(b[col]))
		for j := 1; j < width; j++ {
			x := int32(b[col+j])
			n := 1 << (j - 1)
			for k := range n {
				base := w[pos+k]
				w[pos+n+k] = packed(int32(int16(base))+x, int32(int16(base>>16))+x)
			}
		}
		pos += 1 << (width - 1)
		col += width
		total += int32(int16(w[pos-1] >> 16))
	}
	return total
}

func scanSignsGo(dst []int32, a []byte, w []uint32, total int32) {
	for i := range dst {
		var sum int32
		for g := range 4 {
			for j, key := range a[24*i+6*g : 24*i+6*g+6] {
				bank := 2 * g
				if j >= 2 {
					bank++
				}
				sum += halves(w, 128*bank+int(key>>1))
			}
		}
		dst[i] = 2*sum - total
	}
}

func mulGo(p *Plan, dst []int32, b []int8, w []uint32) {
	if p.signs {
		total := buildSignsGo(w, b)
		scanSignsGo(dst, p.data, w, total)
	} else {
		buildTritsGo(w, b)
		scanTritsGo(dst, p.data, w)
	}
}
