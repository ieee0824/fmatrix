package ternplan

import (
	"encoding/binary"
	"math/bits"
)

// BytePrice describes one 128-column byte book and one four-output product.
// Bytes includes the shared command stream. Peak is the largest row payload
// with its list headers, excluding those shared commands. Instructions counts
// the right table build and A32 scan, including the per-panel fixed costs.
type BytePrice struct {
	Bytes, Peak, Instructions int
}

// BytePrice uses only A and a plain or dual pair candidate from Search.
// No selectors, compressed rows or right-hand data are allocated. The caller
// packs a selected candidate with indexpanel.PackTritByteBook and c.Bytes
// (the original halfword size), not the smaller size returned here.
func (c Candidate) BytePrice(a []int8, m int) (BytePrice, error) {
	if m < 1 || m > 4096 || len(a) != 128*m || c.Method > PDual4 ||
		c.Dual != (c.Method == PDual2 || c.Method == PDual4) || len(c.Hints) != 0 ||
		c.Slots < 128 || c.Slots > 512 || c.Right() > c.Method.Limit() ||
		len(c.Program) > 4*4096 || len(c.Program)%4 != 0 || c.Terms < 0 || c.Terms > 128*m {
		return BytePrice{}, ErrChoice
	}
	lists, rowCost := 2, 13
	if c.Dual {
		lists, rowCost = 1, 10
	}
	if c.Bytes != len(c.Program)+lists*m+2*c.Terms {
		return BytePrice{}, ErrChoice
	}
	if c.Right() > 2048 {
		lists *= 2
		rowCost += 2
	}
	var count byteCounts
	if len(c.Program) == 0 {
		if !count.direct(a, c.Dual) {
			return BytePrice{}, ErrChoice
		}
	} else if !c.validByteProgram() || !count.tiles(a, m, c, lists) {
		return BytePrice{}, ErrChoice
	}
	if count.terms != c.Terms {
		return BytePrice{}, ErrChoice
	}
	// Recompute the build tariff from the physical program. The original
	// halfword scan and its zero-row discount do not apply to this reader.
	c.price(m, 0)
	return BytePrice{
		Bytes:        len(c.Program) + lists*m + count.terms,
		Peak:         lists + count.peak,
		Instructions: c.Build + 12 + (rowCost+5*lists)*m + 5*count.terms - 3*count.discount,
	}, nil
}

type byteCounts struct {
	terms, peak, discount int
}

// 0..7 terms use 5+5t. Otherwise 11+17q+5r, with t=4q+r.
// Both equal 5+5t-3*max(q-2,0). Only the last term depends on how
// a row is split by sign and bank.
func byteDiscount(t int) int { return max(t/4-2, 0) }

func (v *byteCounts) direct(a []int8, dual bool) bool {
	for len(a) != 0 {
		p, n := 0, 0
		for _, x := range a[:128] {
			switch x {
			case 1:
				p++
			case -1:
				n++
			case 0:
			default:
				return false
			}
		}
		v.terms += p + n
		v.peak = max(v.peak, p+n)
		if dual {
			v.discount += byteDiscount(p + n)
		} else {
			v.discount += byteDiscount(p) + byteDiscount(n)
		}
		a = a[128:]
	}
	return true
}

// x and z are even physical slots in a dual book. The low bit of
// physical y carries the sign. A single table uses bit 19 instead.
func byteOperands(word uint32, dual bool) (x, y, z int, minus bool) {
	x, y, z = int(word&511), int(word>>9&511), int(word>>23)
	if dual {
		return x >> 1, y >> 1, z >> 1, y&1 != 0
	}
	return x, y, z, word&(1<<19) != 0
}

func (c Candidate) validByteProgram() bool {
	seen := [8]uint64{^uint64(0), ^uint64(0)}
	for p := c.Program; len(p) > 0; p = p[4:] {
		op := binary.LittleEndian.Uint32(p)
		if op&(1<<18|7<<20) != 0 || c.Dual && op&(1|1<<19|1<<23) != 0 {
			return false
		}
		x, y, z, _ := byteOperands(op, c.Dual)
		if x == y || z >= c.Slots || seen[x>>6]&(1<<(x&63)) == 0 || seen[y>>6]&(1<<(y&63)) == 0 {
			return false
		}
		seen[z>>6] |= 1 << (z & 63)
	}
	return true
}

// Spread a nibble into four separate bytes. A row has at most 128
// terms, so these packed counters never carry into a neighbor.
func byteAccumulate(dest *[4]uint32, x uint32) {
	const spread = 1 | 1<<7 | 1<<14 | 1<<21
	for i := range dest {
		dest[i] += ((x & 15) * spread) & 0x01010101
		x >>= 4
	}
}

func (v *byteCounts) tiles(a []int8, m int, c Candidate, lists int) bool {
	var live [512]uint32
	for first := 0; first < m; first += 16 {
		n := min(16, m-first)
		if first != 0 {
			clear(live[:c.Slots])
		}
		for i := range n {
			at := 128 * (first + i)
			for j, x := range a[at : at+128] {
				switch x {
				case 1:
					live[j] |= 1 << i
				case -1:
					live[j] |= 1 << (i + 16)
				case 0:
				default:
					return false
				}
			}
		}
		for p := c.Program; len(p) > 0; p = p[4:] {
			x, y, z, minus := byteOperands(binary.LittleEndian.Uint32(p), c.Dual)
			b := live[y]
			if minus {
				b = bits.RotateLeft32(b, 16)
			}
			hit := live[x] & b
			live[x] ^= hit
			b ^= hit
			if minus {
				b = bits.RotateLeft32(b, 16)
			}
			live[y] = b
			// A destination may alias a source only after its last use.
			if live[z] != 0 {
				return false
			}
			live[z] = hit
		}
		var lengths [4][4]uint32
		for j, set := range live[:c.Slots] {
			if set == 0 {
				continue
			}
			// For pricing, list order is irrelevant. Keep one or two
			// counters per bank, independent of the reader's traversal.
			if c.Dual {
				byteAccumulate(&lengths[j>>7], set|set>>16)
			} else {
				byteAccumulate(&lengths[2*(j>>8)], set)
				byteAccumulate(&lengths[2*(j>>8)+1], set>>16)
			}
		}
		for i := range n {
			total := 0
			for j := range lists {
				t := int(byte(lengths[j][i>>2] >> (8 * (i & 3))))
				total += t
				v.discount += byteDiscount(t)
			}
			v.terms += total
			v.peak = max(v.peak, total)
		}
	}
	return true
}
