package blockdot

import "unsafe"

// Uniform describes either a signed four-bit matrix using one common
// origin (-8), or a byte matrix in natural order with no reordering.
type Uniform struct {
	m, k, blocks int
	at           int
	raw          []int8
	words        []uint32
}

func (u *Uniform) Bytes() int { return len(u.raw) + 4*cap(u.words) }
func (u *Uniform) WorkLen() int {
	if u.raw != nil {
		return 32 * u.blocks
	}
	return 32*u.blocks + 1
}

func (u *Uniform) Offset() int {
	if u.raw != nil {
		return int(uintptr(unsafe.Pointer(&u.raw[0])) & 31)
	}
	return int(uintptr(unsafe.Pointer(&u.words[u.at])) & 31)
}

func uniformShape(src []int8, m, k int) (*Uniform, error) {
	if m <= 0 || k <= 0 || k > 131071 || len(src)/k != m || len(src)%k != 0 {
		return nil, ErrShape
	}
	b := (k + Width - 1) / Width
	if m > (int(^uint(0)>>1)-60)/Width/b {
		return nil, ErrShape
	}
	return &Uniform{m: m, k: k, blocks: b}, nil
}

// BindBytes borrows the original bytes if every row is a whole
// number of blocks and the first word is aligned. Otherwise one
// zero-padded copy is kept. The source must remain unchanged in use.
func BindBytes(src []int8, m, k int) (*Uniform, error) {
	u, err := uniformShape(src, m, k)
	if err != nil {
		return nil, err
	}
	if k%Width == 0 && uintptr(unsafe.Pointer(&src[0]))&3 == 0 {
		u.raw = src[:len(src):len(src)]
	} else {
		stride := Width * u.blocks
		u.raw = make([]int8, stride*m)
		for i := range m {
			copy(u.raw[i*stride:i*stride+k], src[i*k:(i+1)*k])
		}
	}
	return u, nil
}

// PackSigned maps [-8,7] into nibbles. The order within an 8-element
// group is 0,4,1,5,2,6,3,7 (least significant nibble first). The right
// operand can therefore be loaded in pairs (0,2),(4,6),(1,3),(5,7).
func PackSigned(src []int8, m, k, offset int) (*Uniform, error) {
	u, err := uniformShape(src, m, k)
	if err != nil || uint(offset) >= 32 || offset%4 != 0 {
		return nil, ErrShape
	}
	u.words = make([]uint32, 8*m*u.blocks+15)
	u.at = int((-uintptr(unsafe.Pointer(&u.words[0]))&31)>>2) + offset/4
	words := u.words[u.at : u.at+m*8*u.blocks]
	if k%Width == 0 {
		if !packSigned(words, src) {
			return nil, ErrSpan
		}
	} else {
		for i := range m {
			if !packSigned(words[:8*u.blocks], src[i*k:(i+1)*k]) {
				return nil, ErrSpan
			}
			words = words[8*u.blocks:]
		}
	}
	return u, nil
}

func signedTail(dst []uint32, src []int8) bool {
	for i, v := range src {
		code := uint8(v) + 8
		if code >= 16 {
			return false
		}
		dst[i/8] |= uint32(code) << uint((i&3)*8+(i&4))
	}
	return true
}

func uniformRightTail(dst []uint32, x []int8) int32 {
	clear(dst)
	var s int32
	for i, v := range x {
		d := (i/8)*4 + (i&1)*2 + (i&4)/4
		dst[d] |= uint32(uint16(int16(v))) << uint((i&2)*8)
		s += int32(v)
	}
	return s
}

func (u *Uniform) Right(x []int8, buf []uint32) error {
	if u == nil || u.k == 0 || len(x) != u.k || len(buf) < u.WorkLen() {
		return ErrShape
	}
	sum := uniformRight(buf[:32*u.blocks], x, u.raw == nil)
	if u.raw == nil {
		buf[32*u.blocks] = uint32(-8 * sum)
	}
	return nil
}

func (u *Uniform) Mul(dst []int32, buf []uint32) error {
	if u == nil || u.k == 0 || len(dst) != u.m || len(buf) < u.WorkLen() {
		return ErrShape
	}
	uniformProduct(u, dst, buf)
	return nil
}

func portableUniform(u *Uniform, dst []int32, buf []uint32) {
	for i := range dst {
		var sum int32
		if u.raw == nil {
			sum = int32(buf[32*u.blocks])
		}
		for j, v := range buf[:32*u.blocks] {
			var lo, hi int32
			if u.raw != nil {
				at := (i*u.blocks*8+j/4)*8 + (j&1)*4 + (j&2)/2
				lo, hi = int32(u.raw[at]), int32(u.raw[at+2])
			} else {
				w := u.words[u.at+i*u.blocks*8+j/4] >> uint(4*(j&3))
				lo, hi = int32(w&15), int32(w>>16&15)
			}
			sum += lo*int32(int16(v)) + hi*int32(int16(v>>16))
		}
		dst[i] = sum
	}
}
