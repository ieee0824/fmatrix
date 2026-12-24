package corner

import (
	"math"
	"unsafe"
)

// A coordinate and an owner each need 31 bits. The spare two bits
// encode end (0), continued level (1), and start (2) at a given time.
// Ties between input sides are decided in favor of the left stream.
type streamEvent struct {
	stamp, tag    uint32
	value, moment uint32
}

const continued = uint32(1) << 31

func leftFirst(a, b streamEvent) bool {
	return a.stamp < b.stamp || a.stamp == b.stamp && a.tag&continued <= b.tag&continued
}

// Stream represents one immutable operand, prepared without inspecting
// the other one. It retains no slice belonging to the source Matrix.
type Stream struct {
	owners, k int
	right     bool
	bound     int64
	levels    peak
	area      peak
	lists     int
	events    []streamEvent
}

// PrepareLeftStream compiles the rows of the vertical differences of A.
// A stream can be joined with different right operands of matching height.
func PrepareLeftStream(a *Matrix) (*Stream, error) {
	return prepareStream(a, false)
}

// PrepareRightStream compiles the columns of the horizontal differences of B.
func PrepareRightStream(b *Matrix) (*Stream, error) {
	return prepareStream(b, true)
}

type streamState struct {
	value  int64
	moment uint32
	at     int32
	mass   peak
}

// Contributions to the bound saturate. The moment is used modulo
// 2^32 even when a single independently prepared input has k*bound
// larger than MaxInt64. The product check happens at join time.
func (s *streamState) until(t int32) {
	width := uint64(t - s.at)
	s.at = t
	if s.value > 0 {
		s.mass.positive = min(wordLimit, s.mass.positive+capped(uint64(s.value), width))
	} else if s.value < 0 {
		s.mass.negative = min(wordLimit, s.mass.negative+capped(uint64(-s.value), width))
	}
}

func prepareStream(a *Matrix, right bool) (*Stream, error) {
	if a == nil || !valid(a.m, a.n) {
		return nil, ErrShape
	}
	p := &Stream{owners: a.m, k: a.n, bound: a.bound, lists: 1, right: right}
	src := a.data
	if right {
		p.owners, p.k = a.n, a.m
	} else if len(src) != 0 {
		src = timeOrder(src, p.k)
	}
	if len(src) == 0 {
		return p, nil
	}
	state := make([]streamState, p.owners)
	events := make([]streamEvent, 0, len(src)+min(len(src), p.owners))
	// Within a time group the three buckets grow in place. An insert
	// before two later buckets need move only their first elements.
	for len(src) > 0 {
		t := src[0].Row
		mid, open := len(events), len(events)
		for len(src) > 0 && src[0].Row == t {
			x := src[0]
			src = src[1:]
			s := &state[x.Col]
			s.until(t)
			prev := s.value
			if uint32(prev) == 0 && s.moment != 0 {
				p.lists = 2
			}
			s.value += x.Value
			s.moment += uint32(p.k-int(t)) * uint32(x.Value)
			p.levels.add(s.value)
			e := streamEvent{uint32(t) << 1, uint32(x.Col), uint32(s.value), s.moment}
			i := len(events)
			events = events[:i+1]
			switch {
			case s.value == 0:
				events[i] = events[open]
				events[open] = events[mid]
				events[mid] = e
				mid++
				open++
			case prev != 0:
				e.tag |= continued
				events[i] = events[open]
				events[open] = e
				open++
			default:
				e.stamp++
				events[i] = e
			}
		}
	}
	for i := range state {
		s := &state[i]
		if s.value != 0 {
			s.until(int32(p.k))
			if uint32(s.value) == 0 && s.moment != 0 {
				p.lists = 2
			}
			events = append(events, streamEvent{uint32(p.k) << 1, uint32(i), 0, s.moment})
		}
		p.area.positive = max(p.area.positive, s.mass.positive)
		p.area.negative = max(p.area.negative, s.mass.negative)
	}
	p.events = events
	return p, nil
}

// Dims returns the shape of the operand in its original orientation.
func (s *Stream) Dims() (rows, cols int) {
	if s.right {
		return s.k, s.owners
	}
	return s.owners, s.k
}

// Changes counts all events including virtual closes, before merging.
func (s *Stream) Changes() int { return len(s.events) }

// Bytes returns the retained array capacity, excluding the stream header.
func (s *Stream) Bytes() int64 {
	return int64(cap(s.events)) * int64(unsafe.Sizeof(streamEvent{}))
}

// StreamPlan joins two prepared operands in constant time. Its value
// retains references to both streams but no jointly prepared arrays.
type StreamPlan struct {
	left, right *Stream
	bias        uint32
	lists       int
}

// JoinStreams applies the same range tests as PrepareWordSwitches.
// Either stream can be reused with other partners. JoinStreams and
// StreamPlan.Mul do not allocate on the heap.
func JoinStreams(left, right *Stream) (StreamPlan, error) {
	if left == nil || right == nil || left.right || !right.right ||
		left.k != right.k || left.k <= 0 {
		return StreamPlan{}, ErrShape
	}
	p := StreamPlan{left: left, right: right}
	if left.bound == 0 || right.bound == 0 {
		return p, nil
	}
	if right.bound > math.MaxInt64/left.bound/int64(left.k) {
		return StreamPlan{}, ErrRange
	}
	if left.owners > math.MaxInt-2-right.owners {
		return StreamPlan{}, ErrShape
	}
	lo, hi := wordInterval(left.levels, right.levels, left.k)
	p.bias = uint32(lo)
	if lo+hi >= wordLimit {
		var ok bool
		p.bias, ok = areaBias(lo, hi, left.levels, right.levels, left.area, right.area)
		if !ok {
			return StreamPlan{}, ErrWordRange
		}
	}
	p.lists = max(left.lists, right.lists)
	return p, nil
}

// Dims returns the dimensions of A and B.
func (p StreamPlan) Dims() (m, k, n int) { return p.left.owners, p.left.k, p.right.owners }

// Bytes counts the two input streams once. The join adds no arrays.
func (p StreamPlan) Bytes() int64 { return p.left.Bytes() + p.right.Bytes() }

// WorkLen returns the number of WordSlots required for this pair.
func (p StreamPlan) WorkLen() int {
	if p.lists == 0 {
		return 0
	}
	return p.left.owners + p.right.owners + 2
}

// WorkBytes counts per-call scratch, excluding the output.
func (p StreamPlan) WorkBytes() int64 {
	return int64(p.WorkLen()) * int64(unsafe.Sizeof(WordSlot{}))
}
