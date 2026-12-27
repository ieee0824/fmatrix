//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && duoprobe)

package indexpanel

// DuoMode varies only how the last two or four table lookups are issued.
// See experiments/2026-12-28-zero-duo.md for the matched controls.
type DuoMode uint8

const (
	DuoBase DuoMode = iota
	DuoSerial
	DuoIssue
	DuoPad
	DuoWord
	DuoEarly
)

type DuoPlan struct {
	cuts BitCutPlan
	mode DuoMode
	pad  uint8
}

// PackDuo retains the caller's table selection, pitch, row order and exact
// signed arithmetic. Only the aligned variants can copy the packed bytes.
// The source plan remains usable and can be shared across experiments.
func PackDuo(p *BitCutPlan, mode DuoMode) (*DuoPlan, error) {
	if p == nil || len(p.data) < stripHeader || p.m < 1 || p.k < 1 || mode > DuoEarly {
		return nil, ErrShape
	}
	n := p.Groups()
	if n != 2 && n != 4 {
		return nil, ErrShape
	}
	pad := 0
	q := *p
	if mode >= DuoPad {
		// The byte stream starts just after the variable-size dictionaries.
		// Leave no padding between rows, including the last odd row.
		pad = (n*p.m - len(p.data)) & 3
		if pad != 0 {
			storage := make([]byte, len(p.data)+pad)
			q.data = storage[pad:]
			copy(q.data, p.data)
		}
	}
	return &DuoPlan{q, mode, uint8(pad)}, nil
}

func (p *DuoPlan) Bytes() int    { return p.cuts.Bytes() + int(p.pad) }
func (p *DuoPlan) WorkLen4() int { return p.cuts.WorkLen4() }

func (p *DuoPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.cuts.m <= 0 || len(dst) != 4*p.cuts.m || len(b) != 4*p.cuts.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	return p.duoProduct(dst, b, w)
}
