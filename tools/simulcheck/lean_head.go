package main

import (
	"encoding/binary"
	"math/bits"
)

// Two blocks of seven five-trit bytes have 243^14 < 2^111 states.
// Pack them together and use bit 111 for a statement about the
// complete right operand, not just about those fourteen bytes.
const (
	leanPrefix = 14
	leanRadix  = 243 * 243 * 243 * 243 * 243 * 243 * 243
)

// The rest of the matrix keeps the ordinary byte layout. Both halves
// of the product and the two data blocks fit in uint64.
func leanPut(dst []byte, flag bool) {
	var x, y uint64
	for i := range 7 {
		x = 243*x + uint64(dst[i])
		y = 243*y + uint64(dst[7+i])
	}
	hi, lo := bits.Mul64(x, leanRadix)
	lo, carry := bits.Add64(lo, y, 0)
	hi += carry
	if flag {
		hi |= 1 << 47
	}
	binary.LittleEndian.PutUint64(dst, lo)
	for i := range 6 {
		dst[8+i] = byte(hi >> (8 * i))
	}
}
func leanGet(src []byte) (head [leanPrefix]byte, flag bool) {
	lo := binary.LittleEndian.Uint64(src)
	hi := binary.LittleEndian.Uint64(src[6:]) >> 16
	flag = hi>>47 != 0
	x, y := bits.Div64(hi&((1<<47)-1), lo, leanRadix)
	if x >= leanRadix {
		panic("invalid compressed prefix")
	}
	for i := 6; i >= 0; i-- {
		head[i], head[7+i] = byte(x%243), byte(y%243)
		x, y = x/243, y/243
	}
	return
}

type leanSource struct {
	data          []byte
	head          [213]byte // Supports a label with up to 65536 states.
	prefix        int
	patch         []byte
	first, stride int
}

func (b *leanSource) decodeBit() bool {
	h, safe := leanGet(b.data)
	copy(b.head[:], h[:])
	b.prefix = leanPrefix
	return safe
}

// The right operand is stored in rows of whole five-trit bytes.
// Even a panel starting in the middle of the prefix is valid.
func (b *leanSource) read(out []float32, start int) {
	if start < b.prefix {
		words := min(len(out)/5, b.prefix-start)
		readPlain(out[:5*words], b.head[start:])
		out = out[5*words:]
		start += words
	}
	readPlain(out, b.data[start:])
	if b.patch != nil {
		end := start + len(out)/5
		i := max(0, (start-b.first+b.stride-1)/b.stride)
		for ; i < len(b.patch); i++ {
			idx := b.first + i*b.stride
			if idx >= end {
				break
			}
			copy(out[5*(idx-start):], tritTable[b.patch[i]][:])
		}
	}
}
func (b *leanSource) at(i int) byte {
	if i < b.prefix {
		return b.head[i]
	}
	if b.patch != nil && i >= b.first && (i-b.first)%b.stride == 0 {
		return b.patch[(i-b.first)/b.stride]
	}
	return b.data[i]
}

var leanCounts = func() (c [256]uint64) {
	for i, x := range tritTable {
		for j, v := range x {
			if v != 0 {
				c[i] |= 1 << (12 * j)
			}
		}
	}
	return
}()

// Five columns share an integer addition. K <= 3072 ensures that
// the five 12-bit counters never carry into the next one.
func leanBound(src []byte, k, n int) int {
	if n < 5 || n%5 != 0 || k < 1 || k > 3072 || len(src) != k*(n/5) {
		panic("right column count")
	}
	var best uint64
	for col := range n / 5 {
		var word uint64
		for i := col; i < len(src); i += n / 5 {
			word += leanCounts[src[i]]
		}
		for range 5 {
			best = max(best, word&4095)
			word >>= 12
		}
	}
	return int(best)
}
