package fmatrix

import (
	"encoding/binary"
	"math/bits"
)

// Six-bit row layouts store precisely 12 bytes for 16 codes. Q6Linear
// uses a conventional little-endian bit stream. Q6Rotate packs six pairs
// into normal bitfields and reconstructs two more via rotated XOR. Each
// pair can feed one ARMv6 SMLAD. Both formats use the same row scales.
const (
	Q6Linear ProjectionLayout = Q8Pair32 + 1 + iota
	Q6Rotate
	Q6Literal     // same 6+6+4 fields, conventional literal tail bits
	Q6RotatePair  // two interleaved rows with XOR tail bits
	Q6LiteralPair // two interleaved rows with literal tail bits
)

const (
	sixMask    uint32 = 0x003f003f
	nibbleMask uint32 = 0x000f000f
)

// z[i] holds the two biased values at i and i+8, in bits 0..5 and 16..21.
func packSix(z [8]uint32) (a, b, c uint32) {
	a = z[0]<<4 | z[1]<<10
	b = z[2]<<4 | z[3]<<10
	c = z[4]<<4 | z[5]<<10
	// The high two bits of the last two pairs determine the free
	// nibble of C. Then solve for the free nibbles in A and B, including
	// the bits that cross a halfword boundary in the rotations.
	c |= ((z[6]^a)>>4)&0x00030003 | ((z[7]^b)>>2)&0x000c000c
	a |= (z[6] ^ bits.RotateLeft32(c, 4)) & nibbleMask
	b |= (z[7] ^ bits.RotateLeft32(c, 2)) & nibbleMask
	return
}

func unpackSix(a, b, c uint32) [8]uint32 {
	return [8]uint32{
		(a >> 4) & sixMask, (a >> 10) & sixMask,
		(b >> 4) & sixMask, (b >> 10) & sixMask,
		(c >> 4) & sixMask, (c >> 10) & sixMask,
		(a ^ bits.RotateLeft32(c, 4)) & sixMask,
		(b ^ bits.RotateLeft32(c, 2)) & sixMask,
	}
}

func packLiteral(z [8]uint32) (a, b, c uint32) {
	a = z[0]<<4 | z[1]<<10 | z[6]&nibbleMask
	b = z[2]<<4 | z[3]<<10 | z[7]&nibbleMask
	c = z[4]<<4 | z[5]<<10 | (z[6]>>4)&0x00030003 | (z[7]>>2)&0x000c000c
	return
}

func (p *Projection) putSix(index int, z [8]uint32) {
	var a, b, c uint32
	if p.lanes == 2 {
		// Recover the pairs in x order: A.low, A.high, tail from A,
		// C.low, B.low, B.high, tail from B, C.high.
		z = [8]uint32{z[0], z[1], z[4], z[5], z[3], z[7], z[2], z[6]}
	}
	if p.sixLayout == Q6Literal || p.sixLayout == Q6LiteralPair {
		a, b, c = packLiteral(z)
	} else {
		a, b, c = packSix(z)
	}
	d := p.sixBlock(index)
	binary.LittleEndian.PutUint32(d, a)
	if p.lanes == 1 {
		binary.LittleEndian.PutUint32(d[4:], b)
		binary.LittleEndian.PutUint32(d[8:], c)
	} else {
		binary.LittleEndian.PutUint32(d[8:], c)
		binary.LittleEndian.PutUint32(d[16:], b)
	}
}

func (p *Projection) sixBlock(index int) []byte {
	if p.lanes == 1 {
		return p.data[index/16*12:]
	}
	row, col := index/p.k, index%p.k
	return p.data[(row&^1)*p.k*3/4+col/16*24+4*(row&1):]
}

// Code order is logical row order even for the two-row formats.
func (p *Projection) writeCodes(start int, codes []int8) {
	if p.bits == 6 {
		d := p.data[start*3/4:]
		if p.sixLayout == Q6Linear {
			for i := 0; i < len(codes); i += 4 {
				u := uint32(codes[i]+32) | uint32(codes[i+1]+32)<<6 | uint32(codes[i+2]+32)<<12 | uint32(codes[i+3]+32)<<18
				d[0], d[1], d[2] = byte(u), byte(u>>8), byte(u>>16)
				d = d[3:]
			}
			return
		}
		for i := 0; i < len(codes); i += 16 {
			var z [8]uint32
			for j := range z {
				z[j] = uint32(codes[i+j]+32) | uint32(codes[i+j+8]+32)<<16
			}
			p.putSix(start+i, z)
		}
		return
	}
	for j, q := range codes {
		pos := p.intIndex(start/p.k, start%p.k+j)
		if p.bits == 8 {
			p.data[pos] = byte(q)
		} else {
			shift := uint(4 * (pos & 1))
			p.data[pos/2] = (p.data[pos/2] &^ (15 << shift)) | byte(q+8)<<shift
		}
	}
}

func (p *Projection) six(index int) int32 {
	if p.sixLayout == Q6Linear {
		i := index / 4 * 3
		x := uint32(p.data[i]) | uint32(p.data[i+1])<<8 | uint32(p.data[i+2])<<16
		return int32(x>>uint(6*(index&3))&63) - 32
	}
	d := p.sixBlock(index)
	a := binary.LittleEndian.Uint32(d)
	b := binary.LittleEndian.Uint32(d[4:])
	c := binary.LittleEndian.Uint32(d[8:])
	j := index & 7
	if p.lanes == 2 {
		b = binary.LittleEndian.Uint32(d[16:])
		j = int([8]byte{0, 1, 6, 4, 2, 3, 7, 5}[j])
	}
	z := unpackSix(a, b, c)
	if p.sixLayout == Q6Literal || p.sixLayout == Q6LiteralPair {
		z[6] = a&nibbleMask | (c&0x00030003)<<4
		z[7] = b&nibbleMask | (c&0x000c000c)<<2
	}
	return int32(z[j]>>uint((index&8)*2)&63) - 32
}
