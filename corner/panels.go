package corner

import (
	"math"
	"unsafe"
)

// Panels is an immutable regrouping of one stream by contiguous
// ranges of rows or columns. No other operand is needed at this step.
type Panels struct {
	side  Stream
	limit int
	ends  []int
}

// Split groups the stream into panels of at most limit owners. When
// multiple panels are required, the new storage is independent of s.
// Event coordinates within a panel are local to that panel.
func (s *Stream) Split(limit int) (*Panels, error) {
	if s == nil || s.owners <= 0 || limit <= 0 {
		return nil, ErrShape
	}
	p := &Panels{side: *s, limit: min(limit, s.owners)}
	if len(s.events) == 0 || s.owners <= limit {
		return p, nil
	}
	ends := make([]int, 1+(s.owners-1)/limit)
	for i := range s.events {
		id := int(s.events[i].tag &^ continued)
		ends[id/limit]++
	}
	count := 0
	for i, n := range ends {
		ends[i], count = count, count+n
	}
	events := make([]streamEvent, count)
	for i := range s.events {
		e := s.events[i]
		id := int(e.tag &^ continued)
		group := id / limit
		e.tag -= uint32(group * limit)
		events[ends[group]] = e
		ends[group]++
	}
	p.side.events, p.ends = events, ends
	return p, nil
}

func (p *Panels) events(panel int) []streamEvent {
	if len(p.ends) == 0 {
		return p.side.events
	}
	start := 0
	if panel > 0 {
		start = p.ends[panel-1]
	}
	return p.side.events[start:p.ends[panel]]
}

// Bytes counts retained events and range offsets.
func (p *Panels) Bytes() int64 {
	return p.side.Bytes() + int64(cap(p.ends))*int64(unsafe.Sizeof(int(0)))
}

// PanelPlan merges one row range with one column range at a time.
// It retains the two independent operands, with no joint index.
type PanelPlan struct {
	left, right *Panels
	bias        uint32
	lists       int
}

// JoinPanels checks a pair of independently compiled panels. The
// maximum panel sizes may be different on the two sides.
func JoinPanels(left, right *Panels) (PanelPlan, error) {
	if left == nil || right == nil || left.limit == 0 || right.limit == 0 {
		return PanelPlan{}, ErrShape
	}
	p, err := JoinStreams(&left.side, &right.side)
	if err != nil {
		return PanelPlan{}, err
	}
	if p.lists != 0 && left.limit > math.MaxInt/right.limit {
		return PanelPlan{}, ErrShape
	}
	return PanelPlan{left, right, p.bias, p.lists}, nil
}

// Dims reports the logical dimensions of A and B.
func (p PanelPlan) Dims() (m, k, n int) {
	return p.left.side.owners, p.left.side.k, p.right.side.owners
}

// Bytes counts both retained operand representations once.
func (p PanelPlan) Bytes() int64 { return p.left.Bytes() + p.right.Bytes() }

// WorkLen gives the lengths of the WordSlot and uint32 buffers
// required by Mul or Visit. Empty inputs need neither buffer.
func (p PanelPlan) WorkLen() (slots, words int) {
	if p.lists == 0 {
		return 0, 0
	}
	r, c := p.left.limit, p.right.limit
	return r + c + 2, r * c
}

// WorkBytes excludes the output and the additional sums used by Visit.
func (p PanelPlan) WorkBytes() int64 {
	s, w := p.WorkLen()
	return int64(s)*int64(unsafe.Sizeof(WordSlot{})) + int64(w)*4
}
