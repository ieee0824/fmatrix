//go:build !armprobe || (bookprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
	"unsafe"
)

// For each of four columns the low nibble records nonzeros, the high
// nibble negative entries. The caller has already validated every trit.
func tritBookFour(a, b, c, d uint32) uint32 {
	const keep = 0x11111111
	return a&keep | (b&keep)<<1 | (c&keep)<<2 | (d&keep)<<3
}

// Exchange adjacent nibbles to get eight nonzeros and eight negatives
// per column. The positive set is their exclusive or.
func tritBookEight(a, b uint32) (uint32, uint32) {
	swap := (a>>4 ^ b) & 0x0f0f0f0f
	b ^= swap
	return a ^ swap<<4 ^ b, b
}

func tritBookZip(a, b uint32) (uint32, uint32) {
	swap := (a>>8 ^ b) & 0x00ff00ff
	return a ^ swap<<8, b ^ swap
}

// In mask[j], bit i means +column j, bit i+16 means -column j.
// Full aligned tiles visit four adjacent columns at a time. The partial
// and unaligned paths never read a word spanning input row boundaries.
func tritBookTranspose(mask *[512]uint32, a []int8, n int) {
	if n == 16 && uintptr(unsafe.Pointer(&a[0]))&3 == 0 && binary.NativeEndian.Uint16([]byte{1, 0}) == 1 {
		rows := (*[16][32]uint32)(unsafe.Pointer(&a[0]))
		for j := range 32 {
			p0, n0 := tritBookEight(
				tritBookFour(rows[0][j], rows[1][j], rows[2][j], rows[3][j]),
				tritBookFour(rows[4][j], rows[5][j], rows[6][j], rows[7][j]))
			p1, n1 := tritBookEight(
				tritBookFour(rows[8][j], rows[9][j], rows[10][j], rows[11][j]),
				tritBookFour(rows[12][j], rows[13][j], rows[14][j], rows[15][j]))
			pe, po := tritBookZip(p0, p1)
			ne, no := tritBookZip(n0, n1)
			mask[4*j] = pe&0xffff | ne<<16
			mask[4*j+1] = po&0xffff | no<<16
			mask[4*j+2] = pe>>16 | ne&0xffff0000
			mask[4*j+3] = po>>16 | no&0xffff0000
		}
		return
	}
	clear(mask[:128])
	for i := range n {
		for j, v := range a[128*i : 128*i+128] {
			if v > 0 {
				mask[j] |= 1 << i
			} else if v < 0 {
				mask[j] |= 1 << (i + 16)
			}
		}
	}
}

// Commands are logical even when the right table holds both signs.
// The caller has checked operand indexes, initialization, reserved bits
// and x != y. Overwrite legality still depends on the rows in this tile.
func tritBookApply(mask *[512]uint32, commands []uint32) bool {
	for _, word := range commands {
		x, y, z := word&511, word>>9&511, word>>23
		a, b := mask[x], mask[y]
		var hit uint32
		if word&(1<<19) != 0 {
			hit = a & bits.RotateLeft32(b, 16)
			mask[y] = b ^ bits.RotateLeft32(hit, 16)
		} else {
			hit = a & b
			mask[y] = b ^ hit
		}
		mask[x] = a ^ hit
		if mask[z] != 0 {
			return false
		}
		mask[z] = hit
	}
	return true
}

// The cursors use leading-zero order. A positive bit for row i has
// index 31-i; a negative bit for the same row has index 15-i.
// That lets the ARMv6 compiler use CLZ directly.
func tritBookScatter(dst []byte, words []uint16, low, high, n, limit int, mask []uint32, dual bool) int {
	var at [32]int
	for _, v := range mask {
		for v != 0 {
			index := bits.LeadingZeros32(v&-v) & 31
			at[index]++
			v &= v - 1
		}
	}
	for i := range n {
		p, q := at[31-i], at[15-i]
		if dual {
			at[15-i] = low
			high--
			dst[high] = byte(128 - p - q)
		} else {
			at[31-i], at[15-i] = low, low+p
			high -= 2
			dst[high+1], dst[high] = byte(128-p), byte(128-q)
		}
		low += p + q
	}
	if low > limit {
		return -1
	}
	if words == nil {
		// Byte-aligned destination or big-endian host.
		for j, v := range mask {
			for v != 0 {
				index := bits.LeadingZeros32(v&-v) & 31
				id, k := j, index
				if dual {
					id, k = 2*j+(^index>>4&1), index&15
				}
				pos := 2 * at[k]
				at[k]++
				dst[pos], dst[pos+1] = byte(id<<3), byte(id>>5)
				v &= v - 1
			}
		}
	} else if dual {
		for j, v := range mask {
			for v != 0 {
				index := bits.LeadingZeros32(v&-v) & 31
				k := index & 15
				pos := at[k]
				at[k] = pos + 1
				words[pos] = uint16(j<<4 | (^index&16)>>1)
				v &= v - 1
			}
		}
	} else {
		for j, v := range mask {
			for v != 0 {
				index := bits.LeadingZeros32(v&-v) & 31
				pos := at[index]
				at[index] = pos + 1
				words[pos] = uint16(j << 3)
				v &= v - 1
			}
		}
	}
	return low
}

// dst holds only the row data, with all commands kept separately.
// The caller checks ternary elements and the logical program as above.
func tritBookTile(dst []byte, a []int8, m, slots int, dual bool, commands []uint32) bool {
	lists := 2
	if dual {
		lists = 1
	}
	if m < 1 || m > 4096 || len(a) != 128*m || slots < 128 || slots > 512 || dual && slots > 256 ||
		len(dst) < lists*m || len(dst) > (256+lists)*m || (len(dst)-lists*m)&1 != 0 {
		return false
	}
	limit := (len(dst) - lists*m) / 2
	var words []uint16
	if uintptr(unsafe.Pointer(&dst[0]))&1 == 0 && binary.NativeEndian.Uint16([]byte{1, 0}) == 1 {
		words = unsafe.Slice((*uint16)(unsafe.Pointer(&dst[0])), limit)
	}
	var mask [512]uint32
	low := 0
	for start := 0; start < m; start += 16 {
		n := min(16, m-start)
		tritBookTranspose(&mask, a[128*start:], n)
		clear(mask[128:slots])
		if !tritBookApply(&mask, commands) {
			return false
		}
		low = tritBookScatter(dst, words, low, len(dst)-lists*start, n, limit, mask[:slots], dual)
		if low < 0 {
			return false
		}
	}
	return low == limit
}
