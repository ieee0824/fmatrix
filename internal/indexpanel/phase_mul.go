//go:build !armprobe || phaseprobe

package indexpanel

import "math/bits"

func (p phaseLayout) rowBases() (a, b, c int) {
	if p.swap {
		return p.d1, p.d0, p.outer
	}
	return p.d0, p.d1, p.outer
}

func phaseResult(w []uint32, v uint32, a, b, c int) int64 {
	x := phaseGet(w, a+int(v&255))
	y := phaseGet(w, b+int((v>>8)&511))
	z := phaseGet(w, c+int((v>>17)&511))
	s, t := int64((v>>26)&1)-1, int64((v>>27)&1)-1
	// z contains ceil(P/2) + bias. P and the signed sum have
	// identical parity, including when one is negative.
	return ((x^s)-s+(y^t)-t)>>1 + z
}

func phaseOutput(dst []int32, i int, t int64) {
	r := (*[4]int32)(dst[4*i:])
	r[0] = int32(t)&4095 - 2048
	r[1] = int32(t>>12)&4095 - 2048
	r[2] = int32(t>>24)&4095 - 2048
	r[3] = int32(t>>36)&4095 - 2048
}

func phaseMatches(block *[32]uint32, j uint32) uint32 {
	// A bit which differs on any plane excludes the corresponding row.
	return ^((block[0] ^ -(j & 1)) | (block[1] ^ -(j >> 1 & 1)) |
		(block[2] ^ -(j >> 2 & 1)) | (block[3] ^ -(j >> 3 & 1)))
}

func phaseExtract(block *[32]uint32, i int) uint32 {
	// Read a word pair ending at (or just after) this 28-bit field.
	// Reading backwards for the last word keeps both loads in-bounds.
	at, shift := 4+28*i/32, 28*i%32
	if at == 31 {
		return block[at] >> shift
	}
	return uint32((uint64(block[at])|uint64(block[at+1])<<32)>>shift) & 0xfffffff
}

func (p *Phases) output(dst []int32, w []uint32, j uint32, layout phaseLayout, cursor *int) {
	a, b, c := layout.rowBases()
	offset := 0
	if p.mode == Queue6 {
		*cursor = phaseQueueOutput(dst, w, p.data, j, layout, *cursor)
		offset = len(p.data) / 32 * 32
	}
	if p.mode == Five6 {
		phaseFiveOutput(dst, w, p.data, j, layout)
		offset = len(p.data) / 32 * 32
	}
	if p.mode == Plane6 {
		for ; offset+32 <= len(p.data); offset += 32 {
			group := (*[32]uint32)(p.data[offset:])
			for r := phaseMatches(group, j); r != 0; r &= r - 1 {
				i := bits.TrailingZeros32(r)
				phaseOutput(dst, offset+i, phaseResult(w, phaseExtract(group, i), a, b, c))
			}
		}
	}
	for i, v := range p.data[offset:] {
		if v>>28 == j {
			phaseOutput(dst, offset+i, phaseResult(w, v, a, b, c))
		}
	}
}

// Mul4 always constructs a new table and writes every result exactly once.
// The 14 passes in stream mode touch each phase's rows while its D,D,P
// tables are live. The two D tables share one entry range across passes.
func (p *Phases) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || len(p.data) == 0 || len(b) != 512 || len(w) < p.WorkLen4() || len(dst) != 4*len(p.data) {
		return ErrShape
	}
	if p.mode == Resident6 {
		for i := range 14 {
			phaseBuildD(w, b, i, false)
		}
		for i := range 14 {
			phaseBuildP(w, b, phaseAt(i, false))
		}
		for i, v := range p.data {
			a, b, c := phaseAt(int(v>>28), false).rowBases()
			phaseOutput(dst, i, phaseResult(w, v, a, b, c))
		}
		return nil
	}
	phaseBuildD(w, b, 0, true)
	cursor := 0
	for j := range 14 {
		phaseBuildD(w, b, (j+1)%14, true)
		layout := phaseAt(j, true)
		phaseBuildP(w, b, layout)
		p.output(dst, w, uint32(j), layout, &cursor)
	}
	return nil
}
