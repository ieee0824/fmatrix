//go:build !armprobe || (trifoldprobe && lanesprobe && seamsprobe && passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// SignTrifold stores the 21 Gray ranks of each 128-sign row in four
// words. Each sweep reads its private word and the same fourth word.
type SignTrifold struct {
	data []byte
	m    int
}

func (p *SignTrifold) Bytes() int    { return len(p.data) }
func (p *SignTrifold) WorkLen4() int { return 2 * 509 }

// In each word ranks are A B D E F G C. A,D,F are addressed
// backwards from their shared endpoints. No cross-group propagation.
func rank43(x uint64) uint64 {
	x ^= x >> 1 & 0x3efbefbefbf
	x ^= x >> 2 & 0x1e79e79e79f
	x ^= x >> 4 & 0x6186186187
	return (x ^ 0x7e07e07f) & ((1 << 43) - 1)
}
func rank42(x uint64) uint64 {
	x ^= x >> 1 & 0x1f7df7df7df
	x ^= x >> 2 & 0xf3cf3cf3cf
	x ^= x >> 4 & 0x30c30c30c3
	return (x ^ 0x3f03f03f) & ((1 << 42) - 1)
}

func PackSignTrifold(a []int8, m, k int) (*SignTrifold, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m {
		return nil, ErrShape
	}
	p := &SignTrifold{make([]byte, 16*m), m}
	var flags uint32
	for i := range m {
		z := a[i*128:][:128]
		u, f0 := signTranspose(z)
		v, f1 := signTranspose(z[32:])
		w, f2 := signTranspose(z[64:])
		t, f3 := signTranspose(z[96:])
		flags |= f0 | f1 | f2 | f3
		x := rank43(uint64(u) | uint64(v)<<32)
		y := rank43(uint64(v>>11) | uint64(w)<<21)
		r := rank42(uint64(w>>22) | uint64(t)<<10)
		row := p.data[i*16:][:16]
		binary.LittleEndian.PutUint32(row, bits.RotateLeft32(uint32(x), 3))
		binary.LittleEndian.PutUint32(row[4:], bits.RotateLeft32(uint32(y), 3))
		binary.LittleEndian.PutUint32(row[8:], bits.RotateLeft32(uint32(r), 3))
		binary.LittleEndian.PutUint32(row[12:], uint32(x>>32|y>>32<<11|r>>32<<22))
	}
	if flags&^0x02020202 != 0 {
		return nil, ErrShape
	}
	return p, nil
}

// The physical table order is A B C D E F G. B, E and G each
// start on their predecessor's final slot. C pays back all shifts.
func trifoldTables(w []uint32, b []int8, pass int) [7]int {
	width := 7
	if pass == 2 {
		width = 6
	}
	size := 1 << width
	starts := [7]int{0, size - 1, size + 127, size + 190, size + 254, size + 317, size + 63}
	col := 43 * pass
	var fix uint64
	for i, start := range starts {
		var edge uint64
		if i&1 != 0 {
			edge = roundEntry(w, start)
		}
		signsTable(w[2*start:], b, signsPass{col: col, groups: 1, width: width})
		if i&1 != 0 || i == 6 {
			shift := fix
			if i != 6 {
				shift = roundAdd(edge, tritMinus(roundEntry(w, start)), false)
				fix = roundAdd(fix, tritMinus(shift), false)
			}
			for j := start; j < start+64; j++ {
				putRoundEntry(w, j, roundAdd(roundEntry(w, j), shift, false))
			}
		}
		col += width
		width = 6
	}
	return starts
}

func (p *SignTrifold) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativeTrifold(dst, b, w) {
		return nil
	}
	tmp := dst[2*p.m:]
	for pass := range 3 {
		starts := trifoldTables(w, b, pass)
		for i := range p.m {
			row := p.data[16*i:][:16]
			hi := binary.LittleEndian.Uint32(row[12:]) >> uint(11*pass)
			x := uint64(bits.RotateLeft32(binary.LittleEndian.Uint32(row[4*pass:]), -3)) | uint64(hi)<<32
			width := 7
			if pass == 2 {
				width = 6
				x ^= 0x3f03f03f
			} else {
				x ^= 0x7e07e07f
			}
			var sum uint64
			if pass != 0 {
				sum = uint64(uint32(tmp[2*i])) | uint64(uint32(tmp[2*i+1]))<<32
			}
			for _, start := range starts {
				sum = roundAdd(sum, roundEntry(w, start+int(x&((1<<width)-1))), false)
				x >>= width
				width = 6
			}
			if pass < 2 {
				tmp[2*i], tmp[2*i+1] = int32(sum), int32(sum>>32)
			} else {
				projectStore(dst[4*i:], sum)
			}
		}
	}
	return nil
}
