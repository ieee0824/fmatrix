//go:build !armprobe || (passesprobe && signsprobe && tritprobe && code16probe && statesprobe)

package indexpanel

import "encoding/binary"

// SignPasses stores a sign matrix using the same two lookup sweeps in
// each layout. Direct ranks take exactly one bit per coefficient. Cyclic
// byte displacements trade eight more bytes per row for cheaper addressing.
type SignPasses struct {
	data []byte
	m    int
	mode int
}

func (p *SignPasses) Bytes() int    { return len(p.data) }
func (p *SignPasses) WorkLen4() int { return 1024 }

// Four 5-bit groups followed by two 6-bit groups cover one uint32.
// They use 4*32+2*64 = 256 table entries. Repeat twice per pass.
var passWidths = [12]byte{5, 5, 5, 5, 6, 6, 5, 5, 5, 5, 6, 6}
var passBases = [12]int{0, 32, 64, 96, 128, 192, 256, 288, 320, 352, 384, 448}
var passOrder = [12]int{0, 2, 4, 6, 8, 10, 11, 9, 7, 5, 3, 1}

func (p *SignPasses) stream(pass int) (int, int) {
	size := 8 + 4*(p.mode>>1)
	if p.mode&1 == 0 {
		return pass * size, 2 * size
	}
	return pass * size * p.m, size
}

// PackSignPasses accepts an m-by-128 matrix of +1 and -1. Modes 0 and
// 1 use bit-packed Gray ranks, modes 2 and 3 use displacements. Odd
// modes store the two passes separately, even modes store whole rows.
func PackSignPasses(a []int8, m, k, mode int) (*SignPasses, error) {
	if m < 1 || m > 4096 || k != 128 || len(a) != 128*m || mode < 0 || mode > 3 {
		return nil, ErrShape
	}
	p := &SignPasses{make([]byte, (16+8*(mode>>1))*m), m, mode}
	for pass := range 2 {
		offset, stride := p.stream(pass)
		cursor := 32
		for i := range m {
			start := 128*i + 64*pass
			var packed uint64
			var slots [12]int
			at := 0
			for g, bits := range passWidths {
				var rank int
				for j, x := range a[start+at : start+at+int(bits)] {
					if x != 1 && x != -1 {
						return nil, ErrShape
					}
					rank |= int((x+1)>>1) << uint(j)
				}
				// Inverse Gray code on this group only.
				rank ^= rank >> 1
				rank ^= rank >> 2
				rank ^= rank >> 4
				if mode < 2 {
					packed |= uint64(rank) << uint(at)
				} else {
					slots[g] = passBases[g] + rank
				}
				at += int(bits)
			}
			dst := p.data[offset+i*stride:]
			if mode < 2 {
				binary.LittleEndian.PutUint64(dst, packed)
			} else {
				// Keep the cursor across rows. Entries 1..6 are
				// forward moves; entry 0 and entries 7..11 go back.
				for j, g := range passOrder {
					d := slots[g] - cursor
					if j == 0 || j > 6 {
						d = -d
					}
					if d < 1 || d > 191 {
						return nil, ErrShape
					}
					dst[j] = byte(d)
					cursor = slots[g]
				}
			}
		}
	}
	return p, nil
}

func (p *SignPasses) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativePasses(dst, b, w) {
		return nil
	}
	// Store four running int16 sums at the back of dst. During
	// expansion row i never overwrites an unread half-width row.
	tmp := dst[2*p.m:]
	for pass := range 2 {
		for block := range 2 {
			col := 64*pass + 32*block
			signsTable(w[512*block:], b, signsPass{groups: 4, width: 5, col: col})
			signsTable(w[512*block+256:], b, signsPass{groups: 2, width: 6, col: col + 20})
		}
		offset, stride := p.stream(pass)
		cursor := 32
		for i := range p.m {
			var sum uint64
			if pass == 1 {
				sum = uint64(uint32(tmp[2*i])) | uint64(uint32(tmp[2*i+1]))<<32
			}
			src := p.data[offset+i*stride:]
			if p.mode < 2 {
				ranks := binary.LittleEndian.Uint64(src)
				for g, bits := range passWidths {
					slot := passBases[g] + int(ranks&((1<<bits)-1))
					sum = roundAdd(sum, roundEntry(w, slot), false)
					ranks >>= bits
				}
			} else {
				for j, x := range src[:12] {
					if j == 0 || j > 6 {
						cursor -= int(x)
					} else {
						cursor += int(x)
					}
					sum = roundAdd(sum, roundEntry(w, cursor), false)
				}
			}
			if pass == 0 {
				tmp[2*i], tmp[2*i+1] = int32(sum), int32(sum>>32)
			} else {
				projectStore(dst[4*i:], sum)
			}
		}
	}
	return nil
}
