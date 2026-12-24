// Package blockdot studies exact integer products of a matrix with a
// fresh vector. Every block of 64 values may have a different origin.
package blockdot

import (
	"errors"
	"math"
	"unsafe"
)

var (
	ErrShape = errors.New("blockdot: invalid dimensions, buffers or layout")
	ErrSpan  = errors.New("blockdot: within-block range exceeds 15")
)

const Width = 64
const active = 1 << 16

type Layout int

const (
	Separate Layout = iota // consecutive 32-byte blocks, metadata after the payloads
	Inline                 // 32 bytes and one metadata word
	Padded                 // inline, padded to two 32-byte lines
	Bytes                  // signed bytes in pairs, no metadata or compression
)

// Matrix retains the allocation, including room for a given displacement.
// The two indices of the first block and the strides are in uint32 words.
type Matrix struct {
	m, k, blocks, nonflat int
	data                  []uint32
	x, meta, dx, dm       int
}

func (a *Matrix) Bytes() int   { return cap(a.data) * 4 }
func (a *Matrix) Nonflat() int { return a.nonflat }
func (a *Matrix) Blocks() int  { return a.blocks * a.m }
func (a *Matrix) Offset() int  { return int(uintptr(unsafe.Pointer(&a.data[a.x])) & 31) }
func (a *Matrix) MetaOffset() int {
	if a.dm == 0 {
		return -1
	}
	return int(uintptr(unsafe.Pointer(&a.data[a.meta])) & 31)
}

// Pack describes the signed bytes of A by blocks. The first payload
// begins offset bytes past a 32-byte boundary; all words stay aligned.
// Separate fixes the metadata address independently of offset. The
// trailing slack and full allocation are charged even when zero.
func Pack(src []int8, m, k int, layout Layout, offset int) (*Matrix, error) {
	if m <= 0 || k <= 0 || k > math.MaxInt32/(128*128) || len(src)/k != m ||
		len(src)%k != 0 || uint(offset) >= 32 || offset%4 != 0 {
		return nil, ErrShape
	}
	blocks := (k + Width - 1) / Width
	if m > (math.MaxInt/4-15)/16/blocks {
		return nil, ErrShape
	}
	total := blocks * m
	a := &Matrix{m: m, k: k, blocks: blocks}
	var words int
	switch layout {
	case Separate:
		a.dx, a.dm, words = 8, 1, 9*total
	case Inline:
		a.dx, a.dm, words = 9, 9, 9*total
	case Padded:
		a.dx, a.dm, words = 16, 16, 16*total
	case Bytes:
		a.dx, words = 16, 16*total
	default:
		return nil, ErrShape
	}
	// Seven words for alignment and a full line for displacements
	// without moving the start of the separate metadata array.
	a.data = make([]uint32, words+15)
	base := int((-uintptr(unsafe.Pointer(&a.data[0])) & 31) >> 2)
	a.x = base + offset/4
	if layout == Separate {
		a.meta = base + 8*total + 8
	} else if a.dm != 0 {
		a.meta = a.x + 8
	}
	x, meta := a.x, a.meta
	for i := range m {
		row := src[i*k : (i+1)*k]
		for len(row) != 0 {
			b := row[:min(Width, len(row))]
			if layout == Bytes {
				packBytes(a.data[x:x+16], b)
			} else {
				tag, err := packBlock(a.data[x:x+8], b)
				if err != nil {
					return nil, err
				}
				a.data[meta] = tag
				a.nonflat += int(tag >> 16)
				meta += a.dm
			}
			x += a.dx
			row = row[len(b):]
		}
	}
	return a, nil
}

// Interleave pairs so the low and high halfwords supply consecutive
// vector entries. A shift by 0,4,8 or 12 and one mask extract a pair.
func packBlock(dst []uint32, src []int8) (uint32, error) {
	tag, err := describe(src)
	if err == nil && tag&active != 0 {
		putBlock(dst, src, int8(tag))
	}
	return tag, err
}

func describe(src []int8) (uint32, error) {
	lo, hi := src[0], src[0]
	for _, v := range src[1:] {
		lo, hi = min(lo, v), max(hi, v)
	}
	tag := uint32(uint16(int16(lo)))
	if lo == hi {
		return tag, nil
	}
	if int(hi)-int(lo) > 15 {
		return 0, ErrSpan
	}
	return tag | active, nil
}

func putBlock(dst []uint32, src []int8, lo int8) {
	for i, v := range src {
		shift := uint((i&1)*16 + (i>>1&3)*4)
		dst[i>>3] |= uint32(v-lo) << shift
	}
}

// SXTB16, with and without an 8-bit rotation, extracts adjacent pairs.
func packBytes(dst []uint32, src []int8) {
	for i, v := range src {
		shift := uint((i&1)*16 + (i>>1&1)*8)
		dst[i>>2] |= uint32(uint8(v)) << shift
	}
}
