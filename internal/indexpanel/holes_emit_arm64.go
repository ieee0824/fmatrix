//go:build !armprobe && !purego

package indexpanel

// A TripleOrder changes only the construction of the numerical table.
// The encoder, row order, scan and scratch layout stay unchanged.
type TripleOrder uint8

const (
	TriplePairs TripleOrder = iota + 1
	TripleChain
	TripleStar
)

//go:noescape
func emitFixed(dst *uint32, b *int8, live *byte)

//go:noescape
func emitLookup(dst *uint32, b *int8, live *byte)

//go:noescape
func emitSmall(dst *uint32, b *int8, live *byte)

//go:noescape
func emitPairs(dst *uint32, b *int8, live *byte)

//go:noescape
func emitChain(dst *uint32, b *int8, live *byte)

//go:noescape
func emitStar(dst *uint32, b *int8, live *byte)

// ScheduledHoles retains the complete original plan, including its
// recipes. Only the numerical entries that can be read need to be
// written. The generated schedule never reads the previous workspace.
type ScheduledHoles struct {
	source Product
	h      *Holes
	emit   func(*uint32, *int8, *byte)
}

// ScheduleHoles selects a static program for one of four verified
// 16-of-22 layouts. Other widths and packed six-byte sums are rejected.
func ScheduleHoles(q Product, order TripleOrder) (*ScheduledHoles, error) {
	p := &ScheduledHoles{source: q}
	switch v := q.(type) {
	case *TightHoles:
		if v != nil && v.width == 18 && order == TriplePairs {
			p.h, p.emit = &v.h, emitFixed
		}
	case *LookupHoles:
		if v != nil && !v.blocks && order == TriplePairs {
			p.h, p.emit = &v.h, emitLookup
		}
	case *JoinedHoles:
		if v != nil {
			p.h = &v.h
			switch v.layout {
			case Join18:
				if order == TriplePairs {
					p.emit = emitSmall
				}
			case JoinShared:
				switch order {
				case TriplePairs:
					p.emit = emitPairs
				case TripleChain:
					p.emit = emitChain
				case TripleStar:
					p.emit = emitStar
				}
			}
		}
	}
	if p.emit == nil || p.h.six || p.h.m < 1 || len(p.h.active) != 22 {
		return nil, ErrShape
	}
	return p, nil
}

func (p *ScheduledHoles) Bytes() int    { return p.source.Bytes() }
func (p *ScheduledHoles) WorkLen4() int { return p.source.WorkLen4() }
func (p *ScheduledHoles) row(i int) (int, int) {
	switch v := p.source.(type) {
	case *TightHoles:
		return v.row(i)
	case *LookupHoles:
		return v.row(i)
	case *JoinedHoles:
		return v.row(i)
	}
	panic("invalid triple schedule")
}

func (p *ScheduledHoles) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.h == nil || len(dst) != 4*p.h.m || len(b) != 4*p.h.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	p.emit(&w[0], &b[0], &p.h.active[0])
	var done int
	switch v := p.source.(type) {
	case *TightHoles:
		done = v.tightNative(dst, w, 0)
	case *LookupHoles:
		done = v.scan(dst, w, 0)
	case *JoinedHoles:
		done = v.scan(dst, w)
	}
	for i := done; i < p.h.m; i++ {
		a, c := p.row(i)
		x, y := roundEntry(w, a), roundEntry(w, c)
		for j := range 4 {
			dst[4*i+j] = (int32(int16(x)) + int32(int16(y))) >> 1
			x >>= 16
			y >>= 16
		}
	}
	return nil
}
