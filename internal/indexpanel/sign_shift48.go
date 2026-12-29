//go:build !armprobe || (shift48probe && trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// SignShift48 covers 128 signs by two 48-bit sweeps and a final
// 32-bit sweep. The 16-byte row is read once in total. Each of
// the first two sweeps can pair all its tables by deferring the
// cost of restoring the origin until the last lookup.
type SignShift48 struct {
	data []byte
	m    int
}

func (p *SignShift48) Bytes() int    { return len(p.data) }
func (p *SignShift48) WorkLen4() int { return 2 * 508 }

func rank48(x uint64) uint64 {
	x ^= x >> 1 & 0x7df7df7df7df
	x ^= x >> 2 & 0x3cf3cf3cf3cf
	x ^= x >> 4 & 0xc30c30c30c3
	return (x ^ 0x3f03f03f03f) & ((1 << 48) - 1)
}

func PackSignShift48(a []int8, m, k int) (*SignShift48, error) {
	return packSignShift48(a, m, k, true)
}

// PackSignShift48Go uses the same wire format and reader with only
// the left preparation changed. It also serves as an alignment fallback.
func PackSignShift48Go(a []int8, m, k int) (*SignShift48, error) {
	return packSignShift48(a, m, k, false)
}

func packSignShift48(a []int8, m, k int, native bool) (*SignShift48, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m {
		return nil, ErrShape
	}
	p := &SignShift48{make([]byte, 16*m), m}
	if native {
		if used, ok := nativeShift48Pack(p.data, a, m); used {
			if !ok {
				return nil, ErrShape
			}
			return p, nil
		}
	}
	var flags uint32
	for i := range m {
		z := a[i*128:][:128]
		u, f0 := signTranspose(z)
		v, f1 := signTranspose(z[32:])
		w, f2 := signTranspose(z[64:])
		t, f3 := signTranspose(z[96:])
		flags |= f0 | f1 | f2 | f3
		x := rank48(uint64(u) | uint64(v)<<32)
		y := rank48(uint64(v>>16) | uint64(w)<<16)
		row := p.data[i*12:][:12]
		binary.LittleEndian.PutUint32(row, bits.RotateLeft32(uint32(x), 3))
		binary.LittleEndian.PutUint32(row[4:], bits.RotateLeft32(uint32(y), 3))
		binary.LittleEndian.PutUint32(row[8:], uint32(x>>32|y>>32<<16))
		binary.LittleEndian.PutUint32(p.data[12*m+4*i:], seamRanks(t))
	}
	if flags&^0x02020202 != 0 {
		return nil, ErrShape
	}
	return p, nil
}

// Each translated table agrees with the preceding endpoint. Carry
// the sum of inverse translations until a single independent table
// is available. Return its exact effect also for the Go path.
func shift48Tables(w []uint32, b []int8, pass int, fix uint64) (uint64, [8]int) {
	starts := [8]int{0, 63, 127, 190, 254, 317, 381, 444}
	n, col := 8, 48*pass
	if pass == 2 {
		starts = [8]int{0, 127, 255, 318, 382}
		n = 5
	}
	for j, start := range starts[:n] {
		width := 6
		if pass == 2 && j < 2 {
			width = 7
		}
		var edge uint64
		if j&1 != 0 {
			edge = roundEntry(w, start)
		}
		signsTable(w[2*start:], b, signsPass{col: col, groups: 1, width: width})
		if j&1 != 0 || pass == 2 && j == 4 {
			shift := fix
			if j&1 != 0 {
				shift = roundAdd(edge, tritMinus(roundEntry(w, start)), false)
				fix = roundAdd(fix, tritMinus(shift), false)
			}
			for i := start; i < start+(1<<width); i++ {
				putRoundEntry(w, i, roundAdd(roundEntry(w, i), shift, false))
			}
		}
		col += width
	}
	return fix, starts
}

func (p *SignShift48) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeShift48(dst, b, w) {
		return nil
	}
	return p.mulShift48Go(dst, b, w, false)
}

func (p *SignShift48) mulShift48Go(dst []int32, b []int8, w []uint32, chain bool) error {
	tmp := dst[2*p.m:]
	var fix uint64
	for pass := range 3 {
		var starts [8]int
		if chain && pass < 2 {
			fix, starts = chain48Tables(w, b, pass, fix)
		} else {
			fix, starts = shift48Tables(w, b, pass, fix)
		}
		for i := range p.m {
			var x, sum uint64
			n := 8
			if pass == 2 {
				n = 5
				x = uint64(binary.LittleEndian.Uint32(p.data[12*p.m+4*i:]) ^ 0xfc0fc07f)
			} else {
				row := p.data[12*i:][:12]
				hi := binary.LittleEndian.Uint16(row[8+2*pass:])
				x = (uint64(bits.RotateLeft32(binary.LittleEndian.Uint32(row[4*pass:]), -3)) | uint64(hi)<<32) ^ 0x3f03f03f03f
			}
			if pass != 0 {
				sum = uint64(uint32(tmp[2*i])) | uint64(uint32(tmp[2*i+1]))<<32
			}
			for j, start := range starts[:n] {
				width := 6
				if pass == 2 && j < 2 {
					width = 7
				}
				sum = roundAdd(sum, roundEntry(w, start+int(x&((1<<width)-1))), false)
				x >>= width
			}
			if pass == 2 {
				projectStore(dst[4*i:], sum)
			} else {
				tmp[2*i], tmp[2*i+1] = int32(sum), int32(sum>>32)
			}
		}
	}
	return nil
}
