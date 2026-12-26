//go:build !armprobe || suffixprobe

package indexpanel

import "encoding/binary"

// SuffixMode controls the treatment of rows outside the exact
// 16-bit family. It never changes the set of supported input matrices.
type SuffixMode byte

const (
	ReplaceFive SuffixMode = iota // absolute row, replace using five table indices
	AddThree                      // absolute row, add the final three terms
	GapThree                      // forward gap, add the final three terms
)

// SuffixPlan uses the Code16Side or Code24 stream and reuses the
// existing 9-byte header for the mode, bias count and exception count.
type SuffixPlan struct{ p *CodePlan }

func (s *SuffixPlan) Bytes() int    { return s.p.Bytes() }
func (s *SuffixPlan) WorkLen4() int { return s.p.WorkLen4() }
func (s *SuffixPlan) mode() (CodeMode, SuffixMode) {
	v := s.p.data[0]
	return CodeMode(v & 15), SuffixMode(v >> 4)
}

// Counts returns the number of ordered-pair bias corrections,
// the number of exceptional rows, and the number of gap markers.
func (s *SuffixPlan) Counts() (int, int, int) {
	a, b := s.p.Patches()
	mode, kind := s.mode()
	if kind == GapThree {
		extra := len(s.p.data) - 9 - codePayload(mode, s.p.m) - 4*(a+b)
		return a, b, extra / 4
	}
	return a, b, 0
}

// After the ordinary row pass, value 255 is not needed any more.
// It becomes a singleton for column 127. Zero uses table entry 246.
// All 129 choices fit without allocating a second table.
func suffixIndex(j byte) byte {
	switch {
	case j < 3:
		return 240 + j
	case j < 6:
		return 247 + j - 3
	case j < 126:
		return 6*((j-6)/3) + (j-6)%3
	case j == 126:
		return 253
	case j == 127:
		return 255
	}
	return 246
}

// PackSuffix includes the cost of first building the original plan.
// Unencodable rows all have >=3 real terms. The first two are distinct
// from 127, so both are available before the table slot is recycled.
func PackSuffix(a []int8, m, k int, mode CodeMode, kind SuffixMode, maxPatches int) (*SuffixPlan, error) {
	if (mode != Code16Side && mode != Code24) || kind > GapThree {
		return nil, ErrShape
	}
	p, err := PackCode16(a, m, k, mode, maxPatches)
	if err != nil {
		return nil, err
	}
	s := &SuffixPlan{p}
	if p.Mode() == CodeWide {
		return s, nil
	}
	p.data[0] |= byte(kind) << 4
	_, count := p.Patches()
	if count == 0 {
		return s, nil
	}
	start := len(p.data) - 9*count
	src := p.data[start:]
	if kind == ReplaceFive {
		for i := 0; i < len(src); i += 9 {
			for j := 4; j < 9; j++ {
				src[i+j] = suffixIndex(src[i+j])
			}
		}
		return s, nil
	}
	width, extra := 7, 0
	if kind == GapThree {
		width = 4
		previous := -1
		for i := 0; i < len(src); i += 9 {
			row := int(binary.LittleEndian.Uint32(src[i:]))
			extra += (row - previous - 1) / 255
			previous = row
		}
	}
	dst := make([]byte, start+width*(count+extra))
	copy(dst, p.data[:start])
	tail := dst[start:]
	prev := -1
	for at := 0; at < len(src); at += 9 {
		row := int(binary.LittleEndian.Uint32(src[at:]))
		x, y := suffixIndex(src[at+4]), suffixIndex(src[at+5])
		dst[9+2*row], dst[10+2*row] = min(x, y), max(x, y)
		if kind == GapThree {
			for row-prev > 255 {
				// A zero gap advances 255 rows without touching output.
				tail = tail[4:]
				prev += 255
			}
			tail[0] = byte(row - prev)
			prev = row
			tail = tail[1:]
		} else {
			binary.LittleEndian.PutUint32(tail, uint32(row))
			tail = tail[4:]
		}
		for j := range 3 {
			tail[j] = suffixIndex(src[at+6+j])
		}
		tail = tail[3:]
	}
	p.data = dst
	return s, nil
}

func suffixGo(dst []int32, w []uint32, fix, patch []byte, kind SuffixMode) {
	add := func(row int, v uint64) {
		for j := range 4 {
			dst[4*row+j] += int32(int16(v >> (16 * j)))
		}
	}
	for i := 0; i < len(fix); i += 4 {
		tag := binary.LittleEndian.Uint32(fix[i:])
		add(int(tag>>1), roundEntry(w, 258-int(tag&1)))
	}
	row := -1
	for len(patch) > 0 {
		if kind == GapThree {
			if patch[0] == 0 {
				row += 255
				patch = patch[4:]
				continue
			}
			row += int(patch[0])
			patch = patch[1:]
		} else {
			row = int(binary.LittleEndian.Uint32(patch))
			patch = patch[4:]
		}
		width := 3
		if kind == ReplaceFive {
			width = 5
		}
		v := uint64(0)
		for _, slot := range patch[:width] {
			v = roundAdd(v, roundEntry(w, int(slot)), false)
		}
		if kind == ReplaceFive {
			projectStore(dst[4*row:], v)
		} else {
			add(row, v)
		}
		patch = patch[width:]
	}
}

func (s *SuffixPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if s == nil || s.p == nil || len(dst) != 4*s.p.m || len(b) != 512 || len(w) < s.WorkLen4() {
		return ErrShape
	}
	p := s.p
	mode, kind := s.mode()
	if mode == CodeWide {
		return p.Mul4(dst, b, w)
	}
	first := 9 + codePayload(mode, p.m)
	fixes, patches := p.Patches()
	rows := p.data[9:first]
	native := codeBuildNative(w, b, mode)
	if !native {
		codeBuildGo(w, b, false)
	}
	i := codeScanNative(dst, w, rows, mode)
	if i < p.m {
		codeScanGo(dst, w, rows, mode, i)
	}
	if fixes == 0 && patches == 0 {
		return nil
	}
	border := first + 4*fixes
	fix, patch := p.data[first:border], p.data[border:]
	if patches > 0 {
		w[510], w[511] = w[514], w[515]
	}
	if !native || !suffixNative(dst, w, fix, patch, kind) {
		suffixGo(dst, w, fix, patch, kind)
	}
	return nil
}
