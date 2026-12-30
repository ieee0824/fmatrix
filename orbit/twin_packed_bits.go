package orbit

import (
	"encoding/binary"
	"math/bits"
)

// Labels use whole bytes for cheap direct access, including 24 bits.
// A singleton alphabet has no payload.
func twinByteWidth(universe int) int {
	return (bits.Len(uint(universe-1)) + 7) / 8
}

func twinBitBytes(n int) int { return (n + 7) / 8 }

func twinPut(b []byte, size int, x uint64) {
	switch size {
	case 1:
		b[0] = byte(x)
	case 2:
		binary.LittleEndian.PutUint16(b, uint16(x))
	case 3:
		binary.LittleEndian.PutUint16(b, uint16(x))
		b[2] = byte(x >> 16)
	case 4:
		binary.LittleEndian.PutUint32(b, uint32(x))
	case 8:
		binary.LittleEndian.PutUint64(b, x)
	}
}

func twinGet(b []byte, size int) uint64 {
	switch size {
	case 1:
		return uint64(b[0])
	case 2:
		return uint64(binary.LittleEndian.Uint16(b))
	case 3:
		return uint64(binary.LittleEndian.Uint16(b)) | uint64(b[2])<<16
	case 4:
		return uint64(binary.LittleEndian.Uint32(b))
	case 8:
		return binary.LittleEndian.Uint64(b)
	}
	return 0
}

func twinSignedWord(b []byte, size int) int64 {
	z := 64 - 8*size
	return int64(twinGet(b, size)<<z) >> z
}

func twinMark(b []byte, i int) { b[i>>3] |= 1 << (i & 7) }

func twinMarked(b []byte, i int) bool { return b[i>>3]&(1<<(i&7)) != 0 }

type twinOnes struct {
	b  []byte
	at int
}

// Next set bit, amortized constant time for these streams. No
// random select directory and no temporary expansion of the bitmap.
func (p *twinOnes) next() int {
	j := p.at >> 3
	x := p.b[j] & (byte(255) << (p.at & 7))
	for x == 0 {
		j++
		x = p.b[j]
	}
	i := j*8 + bits.TrailingZeros8(x)
	p.at = i + 1
	return i
}

// Byte-rounded Elias-Fano for strictly increasing physical indices.
// The high-bit universe is <= count. If every high part is zero,
// omit its unary stream. If count==universe, omit both streams.
func twinMonoSize(universe, count int) (low, bytes int) {
	if count == 0 || count == universe {
		return 0, 0
	}
	low = twinByteWidth((universe + count - 1) / count)
	bytes = low * count
	if hi := (universe - 1) >> (8 * low); hi != 0 {
		bytes += twinBitBytes(count + hi)
	}
	return low, bytes
}

type twinMono struct {
	low  []byte
	high twinOnes
	size int
}

func twinMonotone(b []byte, universe, count int) twinMono {
	w, size := twinMonoSize(universe, count)
	return twinMono{b[:count*w], twinOnes{b: b[count*w : size]}, w}
}

func (p twinMono) put(i, x int) {
	twinPut(p.low[i*p.size:], p.size, uint64(x))
	if len(p.high.b) > 0 {
		twinMark(p.high.b, i+(x>>(8*p.size)))
	}
}

func (p *twinMono) get(i int) int {
	if p.size == 0 {
		return i
	}
	x := int(twinGet(p.low[i*p.size:], p.size))
	if len(p.high.b) > 0 {
		x |= (p.high.next() - i) << (8 * p.size)
	}
	return x
}
