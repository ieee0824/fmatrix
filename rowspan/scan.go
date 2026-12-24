// Package rowspan chooses dense intervals and stores nonempty slots outside
// them as individually addressed exceptions. Scan and TwoScan limit the number
// of ranges. ChainSolver selects as many as the row segment warrants.
package rowspan

import (
	"errors"
	"math"
)

var ErrInput = errors.New("rowspan: invalid width, alignment, objective or slot sequence")

// MaxWidth keeps even intermediate scores in a signed 32-bit int.
const MaxWidth = math.MaxInt32 / 32

type Objective uint8

const (
	Loops Objective = iota // Minimize the loop estimate, then payload bytes.
	Bytes                  // Minimize payload bytes, then the loop estimate.
)

// Choice uses [Start,Start+Length) in pair slots. Length is a multiple
// of 8. Payload excludes the common descriptor. Cost includes a fixed
// assumed charge of 12 if a second data stream must be merged.
type Choice struct {
	Start, Length, Exceptions int
	Payload, Cost             int
}

type mark struct{ start, before int }
type window struct{ start, length, covered int }

// Scan accepts occupied pair slots in increasing order. Start initializes
// or reuses a Scan. Each slot may hold one or two signed coefficients.
type Scan struct {
	width, step              int
	objective                Objective
	first, next, last, count int
	seen                     [8]uint8
	marks                    [8][4]mark
	best                     [4]window
}

// Start sets the unpadded width. The table may be extended on the right
// to the next multiple of eight. The start alignment must be 1 or 2.
func (s *Scan) Start(width, alignment int, objective Objective) error {
	if width < 1 || width > MaxWidth || (alignment != 1 && alignment != 2) || objective > Bytes {
		s.width = 0
		return ErrInput
	}
	s.width, s.step, s.objective = width, alignment, objective
	s.first, s.next, s.last, s.count = 0, 0, -1, 0
	s.seen = [8]uint8{}
	s.best = [4]window{}
	return nil
}

// Add consumes the next nonempty slot. An invalid sequence stays invalid
// until Start resets it. Gaps are handled in at most eight iterations.
func (s *Scan) Add(slot int) error {
	if slot < 0 || slot <= s.last || slot >= s.width {
		s.width = 0
		return ErrInput
	}
	base := slot &^ (s.step - 1)
	if s.count == 0 {
		s.first = base
	}
	if base >= s.next {
		s.observe(s.next, base)
		s.next = base + s.step
	}
	s.last = slot
	s.count++
	return nil
}

// AddRun consumes every slot in [start,end). It is equivalent to calling
// Add once per slot but takes constant time even for very long runs. Runs
// may touch. They must be nonempty, ascending and nonoverlapping.
func (s *Scan) AddRun(start, end int) error {
	if start < 0 || start <= s.last || start >= end || end > s.width {
		s.width = 0
		return ErrInput
	}
	if end-start <= 16 {
		for j := start; j < end; j++ {
			_ = s.Add(j)
		}
		return nil
	}
	// Isolate partial groups at a two-slot cut boundary. In particular
	// the first slot may complete the group of an earlier call.
	if start&(s.step-1) != 0 {
		_ = s.Add(start)
		start++
	}
	stop := end &^ (s.step - 1)
	if s.count == 0 {
		s.first = start
	}
	s.observe(s.next, start)
	// Every eight occupied slots added to a dense window save 16
	// bytes and 22 loop units. Each start inside a full run is thus
	// dominated by the earliest one with its residue. For ends keep
	// the latest instead. The next gap includes the boundary stop.
	before := s.count
	for j := start + s.step; j < start+8; j += s.step {
		s.count = before + j - start
		s.observe(j, j)
	}
	for j := stop - 8 + s.step; j < stop; j += s.step {
		s.count = before + j - start
		s.observe(j, j)
	}
	s.count = before + stop - start
	s.next = stop
	s.last = stop - 1
	if stop < end {
		return s.Add(stop)
	}
	return nil
}

func (s *Scan) better(bytes, cost, tie int) bool {
	if s.objective == Bytes {
		cost, bytes = bytes, cost
	}
	return cost < 0 || cost == 0 && (bytes < 0 || bytes == 0 && tie < 0)
}

// All boundaries in [lo,hi] have the same number of earlier slots.
// For each residue only the earliest end and the latest start matter.
func (s *Scan) observe(lo, hi int) {
	p := s.count
	for end := lo; end <= hi && end < lo+8; end += s.step {
		q := end & 7
		old := s.seen[q]
		for t := 0; t < 4; t++ {
			if old&(1<<t) == 0 {
				continue
			}
			prev := s.marks[q][t]
			c := p - prev.before
			length := end - prev.start
			b := &s.best[c&3]
			// For a fixed covered residue, the unknown total cancels.
			d := (length - b.length) / 8
			db := 16*d - 4*(c-b.covered)
			dt := 54*d - 38*(c/4-b.covered/4)
			tie := length - b.length
			if tie == 0 {
				tie = prev.start - b.start
			}
			if b.length == 0 || s.better(db, dt, tie) {
				*b = window{prev.start, length, c}
			}
		}
		// For two starts with the same position residue and count
		// residue, the same subtraction works for every future end.
		start := hi - ((hi - end) & 7)
		t := p & 3
		prev := &s.marks[q][t]
		d := (start - prev.start) / 8
		db := 4*(p-prev.before) - 16*d
		dt := 38*(p/4-prev.before/4) - 54*d
		if old&(1<<t) == 0 || s.better(db, dt, prev.start-start) {
			s.seen[q] = old | 1<<t
			*prev = mark{start, p}
		}
	}
}

func price(start, length, exceptions int) Choice {
	g := length / 8
	b := 16*g + 4*exceptions
	t := 54*g + 38*(exceptions/4) + 11*(exceptions%4)
	if length != 0 && exceptions != 0 {
		b += 4
		t += 12
	}
	return Choice{start, length, exceptions, b, t}
}

func (s *Scan) prefer(a, b Choice) bool {
	tie := a.Length - b.Length
	if tie == 0 {
		tie = a.Start - b.Start
	}
	return s.better(a.Payload-b.Payload, a.Cost-b.Cost, tie)
}

// Finish consumes the scan. With identical scores, it returns the
// shorter dense interval, then the earlier start. Zero slots are valid.
func (s *Scan) Finish() (Choice, error) {
	if s.width == 0 {
		return Choice{}, ErrInput
	}
	padded := (s.width + 7) &^ 7
	s.width = 0
	if s.count == 0 {
		return Choice{}, nil
	}
	s.observe(s.next, padded)
	return s.choose(), nil
}

// choose reads a complete frontier, including the right padding.
func (s *Scan) choose() Choice {
	best := price(0, 0, s.count)
	// The two pure forms avoid the mixed charge. The sparse one is
	// already present. Include the shortest complete cover explicitly.
	length := (s.next - s.first + 7) &^ 7
	if q := price(max(0, s.next-length), length, 0); s.prefer(q, best) {
		best = q
	}
	for _, w := range s.best {
		if w.length == 0 {
			continue
		}
		q := price(w.start, w.length, s.count-w.covered)
		if s.prefer(q, best) {
			best = q
		}
	}
	return best
}

// Select is the slice equivalent of Start, repeated Add and Finish.
func Select(width, alignment int, slots []int, objective Objective) (Choice, error) {
	var s Scan
	if err := s.Start(width, alignment, objective); err != nil {
		return Choice{}, err
	}
	for _, v := range slots {
		if err := s.Add(v); err != nil {
			return Choice{}, err
		}
	}
	return s.Finish()
}
