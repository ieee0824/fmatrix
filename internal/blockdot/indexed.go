package blockdot

import (
	"math"
	"unsafe"
)

// Indexed stores consecutive payloads for nonconstant blocks only.
// Each row in tags starts with (number of nonzero constants, number
// of varying blocks). Then come the constant tags and the varying tags.
// A tag packs the signed origin in the low half, block number in the high.
type Indexed struct {
	m, k, blocks int
	live, flat   int
	payload      []uint32
	tags         []uint32
	x            int
}

func (a *Indexed) Bytes() int   { return 4 * (cap(a.payload) + cap(a.tags)) }
func (a *Indexed) Nonflat() int { return a.live }
func (a *Indexed) Flat() int    { return a.flat }
func (a *Indexed) Offset() int  { return int(uintptr(unsafe.Pointer(&a.payload[a.x])) & 31) }
func (a *Indexed) WorkLen() int { return 33 * a.blocks }

// PackIndex uses temporary storage of one word per block to avoid
// allocating the dense payload. It never retains the input slice.
func PackIndex(src []int8, m, k, offset int) (*Indexed, error) {
	if m <= 0 || k <= 0 || k > math.MaxInt32/(128*128) || len(src)/k != m ||
		len(src)%k != 0 || uint(offset) >= 32 || offset%4 != 0 {
		return nil, ErrShape
	}
	blocks := (k + Width - 1) / Width
	if m > (math.MaxInt/4-15)/10/blocks {
		return nil, ErrShape
	}
	a := &Indexed{m: m, k: k, blocks: blocks}
	info := make([]uint32, m*blocks)
	for i := range m {
		row := src[i*k : (i+1)*k]
		for b := range blocks {
			tag, err := describe(row[b*Width : min((b+1)*Width, k)])
			if err != nil {
				return nil, err
			}
			info[i*blocks+b] = tag
			if tag&active != 0 {
				a.live++
			} else if tag != 0 {
				a.flat++
			}
		}
	}
	a.payload = make([]uint32, 8*a.live+15)
	a.x = int((-uintptr(unsafe.Pointer(&a.payload[0]))&31)>>2) + offset/4
	a.tags = make([]uint32, m+a.live+a.flat)
	pos, at := 0, a.x
	for i := range m {
		row := src[i*k : (i+1)*k]
		params := info[i*blocks : (i+1)*blocks]
		start := pos
		pos++
		for b, tag := range params {
			if tag != 0 && tag&active == 0 {
				a.tags[pos] = uint32(b)<<16 | tag
				pos++
			}
		}
		boundary := pos
		for b, tag := range params {
			if tag&active != 0 {
				a.tags[pos] = uint32(b)<<16 | uint32(uint16(tag))
				pos++
				putBlock(a.payload[at:at+8], row[b*Width:min((b+1)*Width, k)], int8(tag))
				at += 8
			}
		}
		a.tags[start] = uint32(pos-boundary)<<16 | uint32(boundary-start-1)
	}
	return a, nil
}

func (a *Indexed) Right(x []int8, buf []uint32) error {
	if a == nil || a.blocks == 0 || len(x) != a.k || len(buf) < a.WorkLen() {
		return ErrShape
	}
	pairsAndSums(x, buf, a.blocks, true)
	return nil
}

func (a *Indexed) Mul(dst []int32, buf []uint32) error {
	if a == nil || a.blocks == 0 || len(dst) != a.m || len(buf) < a.WorkLen() {
		return ErrShape
	}
	indexProduct(a, dst, buf)
	return nil
}

func portableIndex(a *Indexed, dst []int32, buf []uint32) {
	at, pos := a.x, 0
	for i := range dst {
		count := a.tags[pos]
		pos++
		var sum int32
		total := int(uint16(count)) + int(count>>16)
		for j, tag := range a.tags[pos : pos+total] {
			b := int(tag >> 16)
			sum += int32(int16(tag)) * int32(buf[a.blocks*32+b])
			if j < int(uint16(count)) {
				continue
			}
			for h, z := range buf[32*b : 32*b+32] {
				w := a.payload[at+h/4] >> uint((h%4)*4)
				sum += int32(w&15)*int32(int16(z)) + int32(w>>16&15)*int32(int16(z>>16))
			}
			at += 8
		}
		pos += total
		dst[i] = sum
	}
}
