//go:build !armprobe || (cutsprobe && pitchprobe)

package indexpanel

// PitchPlan is the 128-column, eight-bit BinaryLUT experiment. The
// selectors and table contents are identical at every pitch. Only the
// physical start of each table changes.
type PitchPlan struct {
	m, pitchB, offsetB int
	rows               []byte
}

// PackPitch accepts a row-major binary matrix with 128 columns.
// pitchB is the byte spacing of successive 2 KiB tables. offsetB shifts
// all sixteen together within the caller's fixed-size workspace.
func PackPitch(a []int8, m, k, pitchB, offsetB int) (*PitchPlan, error) {
	if k != 128 || m > 1<<31-1 || (offsetB != 0 && offsetB != 32) {
		return nil, ErrShape
	}
	switch pitchB {
	case 2048, 2080, 2112, 2176:
	default:
		return nil, ErrShape
	}
	p, err := PackBinaryLUT(a, m, k, 8)
	if err != nil {
		return nil, err
	}
	return &PitchPlan{m: m, pitchB: pitchB, offsetB: offsetB, rows: p.rows}, nil
}

func (p *PitchPlan) Bytes() int    { return len(p.rows) }
func (p *PitchPlan) WorkLen4() int { return (15*2176 + 2048 + 32) / 4 }

// Mul4 builds all 4096 four-lane words on every call. Padding, including
// the leading offset and unused space after table 15, is left untouched.
func (p *PitchPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 4*128 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	w = w[p.offsetB/4:]
	stride := p.pitchB / 4
	for g := range 16 {
		var terms [8]uint64
		for j := range terms {
			terms[j] = codeInput(b, 8*g+j, false)
		}
		roundBlockGo(w[g*stride:], 0, terms[:], false)
	}
	if pitchNative(dst, w, p.rows, p.pitchB) {
		return nil
	}
	for i := range p.m {
		var sum uint64
		for g, key := range p.rows[16*i : 16*i+16] {
			sum = roundAdd(sum, roundEntry(w[g*stride:], int(key)), false)
		}
		projectStore(dst[4*i:], sum)
	}
	return nil
}
