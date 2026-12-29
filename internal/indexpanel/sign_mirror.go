//go:build !armprobe || (signmirrorprobe && bytepassesprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// SignMirror uses all eight signs per group but keeps 128 entries per
// table. Bit 7 selects subtraction; the low seven bits index Gray order.
type SignMirror struct {
	data []byte
	m    int
}

func (p *SignMirror) Bytes() int    { return len(p.data) }
func (p *SignMirror) WorkLen4() int { return 1024 }

// invGray(x ^ 255) == invGray(x) ^ 0xaa. Leave the sign bit
// intact and XOR only the low 7 bits for the reflected indices.
func mirrorRanks(x uint32) uint32 {
	v := octetRanks(x)
	return v ^ ((v>>7)&0x01010101)*0x2a
}

func PackSignMirror(a []int8, m, k int) (*SignMirror, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m {
		return nil, ErrShape
	}
	p := &SignMirror{make([]byte, 16*m), m}
	var flags uint32
	for i := range m {
		for pass := range 4 {
			x, f := signTranspose(a[128*i+32*pass:])
			flags |= f
			binary.LittleEndian.PutUint32(p.data[4*(pass*m+i):], mirrorRanks(x))
		}
	}
	if flags&^0x02020202 != 0 {
		return nil, ErrShape
	}
	return p, nil
}

// Gray sequence on the first seven bits, with the last sign always -1.
func mirrorTables(w []uint32, b []int8, col int) {
	for g := range 4 {
		var delta [7]uint64
		var v uint64
		for j := range 8 {
			u := codeInput(b, col+8*g+j, false)
			if j < 7 {
				delta[j] = roundAdd(u, u, false)
			}
			v = roundAdd(v, tritMinus(u), false)
		}
		putRoundEntry(w, 128*g, v)
		for i := 1; i < 128; i++ {
			j := bits.TrailingZeros(uint(i))
			d := delta[j]
			if i&(2<<j) != 0 {
				d = tritMinus(d)
			}
			v = roundAdd(v, d, false)
			putRoundEntry(w, 128*g+i, v)
		}
	}
}

// Mul4 writes a full m by 4 result. The caller provides disjoint
// right, output and work buffers. No heap allocation during products.
func (p *SignMirror) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < 1024 {
		return ErrShape
	}
	if p.nativeMirror(dst, b, w) {
		return nil
	}
	tmp := dst[2*p.m:]
	for pass := range 4 {
		mirrorTables(w, b, 32*pass)
		for i := range p.m {
			var v uint64
			if pass != 0 {
				v = uint64(uint32(tmp[2*i])) | uint64(uint32(tmp[2*i+1]))<<32
			}
			a := p.data[4*(pass*p.m+i):][:4]
			for g, c := range a {
				u := roundEntry(w, 128*g+int(c&127))
				if c&128 != 0 {
					u = tritMinus(u)
				}
				v = roundAdd(v, u, false)
			}
			if pass == 3 {
				projectStore(dst[4*i:], v)
			} else {
				tmp[2*i], tmp[2*i+1] = int32(v), int32(v>>32)
			}
		}
	}
	return nil
}
