package worddot

import "math/bits"

// Label a set by the nonzero four-bit digits in it (bits 0..14).
// A recipe stores up to four nonzero signed nibbles, low digit first.
func digitMask(v int8) uint16 {
	if v == 0 || v < -8 || v > 7 {
		return 0
	}
	return 1 << ((uint8(v) & 15) - 1)
}

func signedNibble(v uint16) int8 { return int8(v<<4) >> 4 }

type catalog []uint16

// Two's complement covers every set with four labels. A smaller
// recipe has at most three, covering at most seven nonzero digits.
// Visit all triples with repetition, then their submasks, skipping
// the smaller sets handled directly by recipe.
func newCatalog() catalog {
	table := make(catalog, 1<<15)
	for a := int8(-8); a <= 7; a++ {
		if a == 0 {
			continue
		}
		for b := a; b <= 7; b++ {
			if b == 0 {
				continue
			}
			ab := digitMask(a) | digitMask(b) | digitMask(a+b)
			for c := b; c <= 7; c++ {
				if c == 0 {
					continue
				}
				all := ab | digitMask(c) | digitMask(a+c) | digitMask(b+c) | digitMask(a+b+c)
				code := uint16(a)&15 | (uint16(b)&15)<<4 | (uint16(c)&15)<<8
				for s := all; s != 0; s = (s - 1) & all {
					if bits.OnesCount16(s) >= 4 {
						table[s] = code
					}
				}
			}
		}
	}
	return table
}

// Only four-bit inputs have enough distinct digits to call for a
// catalog. For a three-element set two generators work exactly when
// one of the values is the sum of the other two.
func (t catalog) recipe(s uint16) uint16 {
	size := bits.OnesCount16(s)
	if size >= 4 {
		if size <= 7 && t[s] != 0 {
			return t[s]
		}
		return 0x8421
	}
	if s == 0 {
		return 0
	}
	a := uint16(bits.TrailingZeros16(s) + 1)
	s &= s - 1
	if s == 0 {
		return a
	}
	b := uint16(bits.TrailingZeros16(s) + 1)
	s &= s - 1
	if s == 0 {
		return a | b<<4
	}
	c := uint16(bits.TrailingZeros16(s) + 1)
	x, y, z := signedNibble(a), signedNibble(b), signedNibble(c)
	switch {
	case x+y == z:
		return a | b<<4
	case x+z == y:
		return a | c<<4
	case y+z == x:
		return b | c<<4
	}
	return a | b<<4 | c<<8
}

func termCount(code uint16) int { return (bits.Len16(code) + 3) / 4 }

// Each output word combines a signed coefficient in the high nibble
// and an absolute table address in the low twelve bits. No zero digit
// enters the selected masks. The ordinary four-plane case reads the
// digit bits directly.
func emitBasis(dst []uint16, src []int8, offset, code uint16) {
	var masks [4]uint16
	if code == 0x8421 {
		for j, v := range src {
			x := uint16(v)
			masks[0] |= (x & 1) << j
			masks[1] |= ((x >> 1) & 1) << j
			masks[2] |= ((x >> 2) & 1) << j
			masks[3] |= ((x >> 3) & 1) << j
		}
	} else if code < 16 {
		for j, v := range src {
			if v != 0 {
				masks[0] |= 1 << j
			}
		}
	} else {
		a, b, c := signedNibble(code), signedNibble(code>>4), signedNibble(code>>8)
		for j, v := range src {
			h := uint16(1) << j
			switch v {
			case 0:
			case a:
				masks[0] |= h
			case b:
				masks[1] |= h
			case c:
				masks[2] |= h
			case a + b:
				masks[0] |= h
				masks[1] |= h
			case a + c:
				masks[0] |= h
				masks[2] |= h
			case b + c:
				masks[1] |= h
				masks[2] |= h
			default:
				masks[0] |= h
				masks[1] |= h
				masks[2] |= h
			}
		}
	}
	for i := 0; code != 0; i++ {
		dst[i] = code<<12 | offset | masks[i]
		code >>= 4
	}
}
