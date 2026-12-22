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

// code order is logical row order even for the two-row formats.
func (p *Projection) writeCodes(start int, codes []int8) {
	if p.bits == 6 {
		d := p.data[start*3/4:]
		if !p.rotate {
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
			a, b, c := packSix(z)
			binary.LittleEndian.PutUint32(d, a)
			binary.LittleEndian.PutUint32(d[4:], b)
			binary.LittleEndian.PutUint32(d[8:], c)
			d = d[12:]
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
	if !p.rotate {
		i := index / 4 * 3
		x := uint32(p.data[i]) | uint32(p.data[i+1])<<8 | uint32(p.data[i+2])<<16
		return int32(x>>uint(6*(index&3))&63) - 32
	}
	d := p.data[index/16*12:]
	z := unpackSix(binary.LittleEndian.Uint32(d), binary.LittleEndian.Uint32(d[4:]), binary.LittleEndian.Uint32(d[8:]))
	return int32(z[index&7]>>uint((index&8)*2)&63) - 32
}
