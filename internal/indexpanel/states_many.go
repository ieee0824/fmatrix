//go:build !armprobe

package indexpanel

// StateBytes measures the same byte-per-field representation while
// extending the three-table SIMD scan to four through eight tables.
type StateBytes struct{ p *StateTables }

func (p *StateTables) WideBytes() (*StateBytes, error) {
	if p == nil || p.m < 1 || !p.byteRows {
		return nil, ErrShape
	}
	return &StateBytes{p}, nil
}

func (s *StateBytes) Bytes() int    { return s.p.Bytes() }
func (s *StateBytes) WorkLen4() int { return s.p.WorkLen4() }
func (s *StateBytes) Mul4(dst []int32, b []int8, w []uint32) error {
	if s == nil || s.p == nil || len(dst) != 4*s.p.m || len(b) != 4*s.p.k || len(w) < s.WorkLen4() {
		return ErrShape
	}
	var d stateLayout
	rows := s.p.build(w, b, &d)
	first := stateManyNative(dst, w, rows, &d)
	if first*4 < len(dst) {
		stateRowsGo(dst, w, rows, &d, first)
	}
	return nil
}
