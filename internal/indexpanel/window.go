//go:build !armprobe || windowprobe

package indexpanel

import "math/bits"

// Window encodes a batch of local rows. Each support must fit in one
// circular interval of 24 consecutive positions. The start may vary.
type Window struct {
	words  []uint16
	stride int
}

const (
	winPairs   = 15 * 128
	winEntries = winPairs + 128
)

// The hole mask is in decreasing bit order, so CLZ gives the next
// position. The low 7 bits are the start of the enclosing window.
func winPairsOf(mask uint32) (ids [4]uint32) {
	start := mask & 127
	for i := range ids {
		x := bits.LeadingZeros32(mask)
		mask &^= 1 << (31 - x)
		y := bits.LeadingZeros32(mask)
		mask &^= 1 << (31 - y)
		ids[i] = uint32(y-x-1)<<7 | ((start + uint32(x)) & 127)
	}
	return
}

// At least one end is occupied. The four hole distances have sum
// <= 22-3 = 19. At most one is >= 9. Put it in the first field.
func winCode(row *[16]byte) (mask uint32, ids [4]uint32, ok bool) {
	first, last := int(row[0]), int(row[15])
	if last-first > 23 {
		j := 1
		for j < 16 && int(row[j])-int(row[j-1]) < 105 {
			j++
		}
		if j == 16 {
			return
		}
		first, last = int(row[j]), 128+int(row[j-1])
	}
	for _, start := range [2]int{first, last - 23} {
		mask = 0xffffff00 | uint32(start&127)
		for _, x := range row {
			mask &^= 1 << (31 - ((int(x) - start) & 127))
		}
		ids = winPairsOf(mask)
		for i := 1; i < 4; i++ {
			if ids[i] > ids[0] {
				ids[0], ids[i] = ids[i], ids[0]
			}
		}
		if ids[0] < winPairs {
			return mask, ids, true
		}
	}
	return
}

// PackWindow takes sorted, distinct columns. Width 4 stores an explicit
// hole mask. Widths 6 and 8 store the same five precomputed table ranks,
// with two padding bytes in the latter.
func PackWindow(cols []byte, m, k, d, width int) (*Window, error) {
	if k != 128 || d != 16 || (width != 4 && width != 6 && width != 8) || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	stride := width >> 1
	p := &Window{words: make([]uint16, m*stride), stride: stride}
	for i := range m {
		code, ids, ok := winCode((*[16]byte)(cols[16*i : 16*i+16]))
		if !ok {
			return nil, ErrShape
		}
		w := p.words[i*stride:]
		if stride != 2 {
			code = code&127 | ids[0]<<7 | ids[1]<<18 | ids[2]<<28
			w[2] = uint16(ids[2]>>4 | ids[3]<<6)
		}
		w[0], w[1] = uint16(code), uint16(code>>16)
	}
	return p, nil
}

func (p *Window) Bytes() int    { return 2 * len(p.words) }
func (p *Window) WorkLen4() int { return 2 * winEntries }

func winDecode(w []uint16) (uint32, [4]uint32) {
	lo := uint32(w[0]) | uint32(w[1])<<16
	start := lo & 127
	if len(w) == 2 {
		return start, winPairsOf(lo)
	}
	hi := uint32(w[2])
	return start, [4]uint32{lo >> 7 & 2047, lo >> 18 & 1023, (lo>>28 | hi<<4) & 1023, hi >> 6}
}

func winFill(work []uint32, b []int8, native bool) {
	ds := [15]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	if native {
		var ext circleRight
		copy(ext.b[:], b)
		copy(ext.b[512:], b[:15*4])
		bandFill(&work[0], &ext.b[0], &ds[0], len(ds))
		winSums(&work[2*winPairs], &work[0])
		return
	}
	(&Bands{ds: ds[:]}).fill(work, b, false)
	// Deliberately sum the 24 input rows directly in the portable path.
	for i := range 128 {
		var sum [4]int16
		for j := range 24 {
			k := 4 * ((i + j) & 127)
			for c := range 4 {
				sum[c] += int16(b[k+c])
			}
		}
		for h := range 2 {
			work[2*(winPairs+i)+h] = uint32(uint16(sum[2*h])) | uint32(uint16(sum[2*h+1]))<<16
		}
	}
}

func (p *Window) Mul4(dst []int32, b []int8, work []uint32) error {
	if p == nil || len(p.words) == 0 || len(dst) != 4*(len(p.words)/p.stride) || len(b) != 512 || len(work) < p.WorkLen4() {
		return ErrShape
	}
	native := quotaNative(b, work)
	winFill(work, b, native)
	if native {
		winRows(&dst[0], &p.words[0], &work[0], len(dst)>>2, p.stride)
		return nil
	}
	for i := 0; i < len(p.words); i += p.stride {
		x, ids := winDecode(p.words[i : i+p.stride])
		for c := range 4 {
			j, shift := c>>1, 16*(c&1)
			sum := int32(int16(work[2*(winPairs+int(x))+j] >> shift))
			for _, id := range ids {
				sum -= int32(int16(work[2*int(id)+j] >> shift))
			}
			dst[c] = sum
		}
		dst = dst[4:]
	}
	return nil
}
