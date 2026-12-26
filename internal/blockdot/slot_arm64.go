//go:build chainbench && !purego

package blockdot

// PlanSlot4 lets a benchmark copy a frozen schedule to the same two
// backing arrays before each measurement. It is not safe for concurrent use.
// The T factor is borrowed and must be identical across the schedules.
type PlanSlot4 struct {
	heads []uint32
	ids   []uint16
	Span  ScanRefs4
	Order OrderedRefs4
}

func NewPlanSlot4(p *ScanRefs4, orders []*OrderedRefs4) *PlanSlot4 {
	h, k := len(p.spans), len(p.code)
	for _, v := range orders {
		if v.left.parts != p.left.parts {
			panic("different partial products")
		}
		h, k = max(h, len(v.desc)), max(k, len(v.data))
	}
	return &PlanSlot4{heads: make([]uint32, h), ids: make([]uint16, k)}
}

func (s *PlanSlot4) LoadSpan(p *ScanRefs4) {
	s.Span = *p
	s.Span.spans = s.heads[:len(p.spans):len(p.spans)]
	s.Span.code = s.ids[:len(p.code):len(p.code)]
	copy(s.Span.spans, p.spans)
	copy(s.Span.code, p.code)
}

func (s *PlanSlot4) LoadOrder(p *OrderedRefs4) {
	s.Order = *p
	s.Order.desc = s.heads[:len(p.desc):len(p.desc)]
	s.Order.data = s.ids[:len(p.data):len(p.data)]
	copy(s.Order.desc, p.desc)
	copy(s.Order.data, p.data)
}
