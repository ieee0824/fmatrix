package blockdot

import (
	"math"
	"math/bits"
	"unsafe"
)

// BitKind selects what to keep alongside a one-bit-per-block directory.
type BitKind uint8

const (
	View8   BitKind = iota // same borrowing contract as BindBytes
	Blocks8                // only nonzero blocks, in natural byte order
	Blocks4                // only nonzero blocks, in PackSigned order
)

// Bitmap makes a single decision per group of up to 32 blocks. Bit 31
// denotes the first block, so CLZ visits set bits in left-to-right order.
type Bitmap struct {
	m, k, blocks, used, at int
	kind                   BitKind
	masks, words           []uint32
	raw                    []int8
}

func (a *Bitmap) Used() int { return a.used }
func (a *Bitmap) Bytes() int {
	return 4*(len(a.masks)+len(a.words)) + len(a.raw)
}
func (a *Bitmap) WorkLen() int {
	if a.used == 0 {
		return 0
	}
	if a.kind == Blocks4 {
		return 33 * a.blocks
	}
	return 32 * a.blocks
}
func (a *Bitmap) Offset() int {
	if len(a.raw) != 0 {
		return int(uintptr(unsafe.Pointer(&a.raw[a.at])) & 31)
	}
	if len(a.words) != 0 {
		return int(uintptr(unsafe.Pointer(&a.words[a.at])) & 31)
	}
	return 0
}

// PackBitmap accepts arbitrary signed bytes in both byte variants. Blocks4
// rejects out-of-domain values, including in the unpadded part of a tail.
func PackBitmap(src []int8, m, k int, kind BitKind) (*Bitmap, error) {
	if m <= 0 || k <= 0 || k > math.MaxInt32/(128*128) || len(src)/k != m ||
		len(src)%k != 0 || kind > Blocks4 {
		return nil, ErrShape
	}
	b := (k + Width - 1) / Width
	g := (b + 31) / 32
	if m > (math.MaxInt-31)/(b*Width+4*g) {
		return nil, ErrShape
	}
	a := &Bitmap{m: m, k: k, blocks: b, kind: kind, masks: make([]uint32, m*g)}
	if kind == View8 {
		if k%Width == 0 && uintptr(unsafe.Pointer(&src[0]))&3 == 0 {
			a.raw = src[:len(src):len(src)]
		} else {
			stride := b * Width
			a.raw = make([]int8, stride*m)
			for i := range m {
				copy(a.raw[i*stride:i*stride+k], src[i*k:(i+1)*k])
			}
			src, k = a.raw, stride
		}
	}
	for i := range m {
		row := src[i*k : (i+1)*k]
		for j := range g {
			next := min(len(row), 32*Width)
			mask := blockMask(row[:next])
			a.masks[i*g+j] = mask
			a.used += bits.OnesCount32(mask)
			row = row[next:]
		}
	}
	if kind == View8 || a.used == 0 {
		return a, nil
	}
	var words []uint32
	var data []int8
	if kind == Blocks4 {
		a.words = make([]uint32, a.used*8+7)
		a.at = int((-uintptr(unsafe.Pointer(&a.words[0])) & 31) >> 2)
		words = a.words[a.at : a.at+8*a.used]
	} else {
		a.raw = make([]int8, a.used*Width+31)
		a.at = int(-uintptr(unsafe.Pointer(&a.raw[0])) & 31)
		data = a.raw[a.at : a.at+Width*a.used]
	}
	// Copy maximal nonzero runs within each word. A run ending in a
	// partial block leaves its padding zero, as does the right vector.
	for i := range m {
		row := src[i*k : (i+1)*k]
		for j, mask := range a.masks[i*g : (i+1)*g] {
			for mask != 0 {
				p := bits.LeadingZeros32(mask)
				n := bits.LeadingZeros32(^(mask << p))
				lo := (j*32 + p) * Width
				run := row[lo:min(k, lo+n*Width)]
				if kind == Blocks4 {
					if !packSigned(words[:n*8], run) {
						return nil, ErrSpan
					}
					words = words[n*8:]
				} else {
					copy(data[:n*Width], run)
					data = data[n*Width:]
				}
				mask &= math.MaxUint32 >> (p + n)
			}
		}
	}
	return a, nil
}

func portableMask(src []int8) uint32 {
	var mask uint32
	for i, v := range src {
		if v != 0 {
			mask |= uint32(1<<31) >> (i / Width)
		}
	}
	return mask
}

func (a *Bitmap) Right(x []int8, buf []uint32) error {
	if a == nil || a.k == 0 || len(x) != a.k || len(buf) < a.WorkLen() {
		return ErrShape
	}
	if a.used == 0 {
		return nil
	}
	if a.kind == Blocks4 {
		for j := range a.blocks {
			part := x[j*Width : min(len(x), (j+1)*Width)]
			sum := uniformRight(buf[j*32:(j+1)*32], part, true)
			buf[32*a.blocks+j] = uint32(-8 * sum)
		}
	} else {
		uniformRight(buf[:32*a.blocks], x, false)
	}
	return nil
}

func (a *Bitmap) Mul(dst []int32, buf []uint32) error {
	if a == nil || a.k == 0 || len(dst) != a.m || len(buf) < a.WorkLen() {
		return ErrShape
	}
	if a.used == 0 {
		clear(dst)
		return nil
	}
	bitmapProduct(a, dst, buf)
	return nil
}

func portableBitmap(a *Bitmap, dst []int32, buf []uint32) {
	g := (a.blocks + 31) / 32
	used := 0
	for i := range dst {
		var sum int32
		for j, mask := range a.masks[i*g : (i+1)*g] {
			for mask != 0 {
				p := bits.LeadingZeros32(mask)
				mask &^= uint32(1<<31) >> p
				block := j*32 + p
				if a.kind == Blocks4 {
					sum += int32(buf[32*a.blocks+block])
				}
				for r, v := range buf[32*block : 32*(block+1)] {
					var lo, hi int32
					if a.kind == Blocks4 {
						w := a.words[a.at+8*used+r/4] >> (4 * (r & 3))
						lo, hi = int32(w&15), int32((w>>16)&15)
					} else {
						q := used
						if a.kind == View8 {
							q = i*a.blocks + block
						}
						at := a.at + q*Width + 8*(r/4) + 4*(r&1) + (r&2)/2
						lo, hi = int32(a.raw[at]), int32(a.raw[at+2])
					}
					sum += lo*int32(int16(v)) + hi*int32(int16(v>>16))
				}
				used++
			}
		}
		dst[i] = sum
	}
}
