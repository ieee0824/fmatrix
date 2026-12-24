// Package proximity counts the minimum number of one- and two-term
// records needed by sparse rows for every allowed pairing distance.
// It does not materialize the pairs or the right operand.
package proximity

import (
	"errors"
	"math"
)

var ErrShape = errors.New("proximity: invalid dimensions, policy or sparse column order")

// Policy cuts each row into fixed segments of Span columns. Radius
// is the largest separation to examine within a segment, including
// distances at which nothing changes. Group is the kernel unroll width.
type Policy struct {
	Span, Radius, Group int
}

// Count describes a minimum-record encoding. Groups and Tail are
// accumulated separately within each segment of each row.
type Count struct {
	Records, Groups, Tail int64
}

// Profile.ByRadius[0] uses only singletons. All subsequent entries
// use the same segment boundaries. Occupied counts nonempty segments.
type Profile struct {
	Segments, Occupied int64
	ByRadius           []Count
}

type point struct {
	run, owner, next, remaining int32
}

type scan struct {
	p              Policy
	out            Profile
	heads          []int32
	points         []point
	at, base, prev int
}

func invalid(m, k int, p Policy) bool {
	return m <= 0 || k <= 0 || p.Span <= 0 || p.Radius < 0 || p.Group <= 0 ||
		m > math.MaxInt32 || k > math.MaxInt32 || p.Group > math.MaxInt32 ||
		p.Radius >= math.MaxInt/24 || p.Radius >= math.MaxInt32
}

func makeScan(m, k, limit int, p Policy) (*scan, error) {
	if invalid(m, k, p) {
		return nil, ErrShape
	}
	p.Span = min(p.Span, k)
	n := min(p.Span-1, p.Radius)
	capacity := min(int64(limit), int64(p.Span)+int64(n))
	if capacity > math.MaxInt32 || capacity > math.MaxInt/16 {
		return nil, ErrShape
	}
	return &scan{
		p:     p,
		out:   Profile{Segments: int64(m) * int64(1+(k-1)/p.Span), ByRadius: make([]Count, p.Radius+1)},
		heads: make([]int32, n+1), points: make([]point, int(capacity)),
	}, nil
}

// Dense counts signed bytes in row-major order, without constructing a
// sparse copy. Aside from the result it uses O(Span + Radius) storage.
func Dense(a []int8, m, k int, p Policy) (Profile, error) {
	if k <= 0 || len(a)/k != m || len(a)%k != 0 {
		return Profile{}, ErrShape
	}
	s, err := makeScan(m, k, len(a), p)
	if err != nil {
		return Profile{}, err
	}
	for i := range m {
		row := a[i*k : (i+1)*k]
		for len(row) > 0 {
			n := min(len(row), s.p.Span)
			for j, v := range row[:n] {
				if v != 0 {
					s.add(j)
				}
			}
			s.end()
			row = row[n:]
		}
	}
	return s.result(), nil
}

// Sparse uses zero-based, strictly increasing nonzero column positions
// within each row. ends contains one cumulative exclusive end per row.
// Missing segments, including empty rows, cost no scan over their columns.
func Sparse(columns, ends []int, k int, p Policy) (Profile, error) {
	if len(ends) == 0 || ends[len(ends)-1] != len(columns) {
		return Profile{}, ErrShape
	}
	s, err := makeScan(len(ends), k, len(columns), p)
	if err != nil {
		return Profile{}, err
	}
	lo := 0
	for _, hi := range ends {
		if hi < lo || hi > len(columns) {
			return Profile{}, ErrShape
		}
		prev, stop := -1, s.p.Span
		for _, j := range columns[lo:hi] {
			if j <= prev || j >= k {
				return Profile{}, ErrShape
			}
			if j >= stop {
				s.end()
				base := j - j%s.p.Span
				stop = base + min(s.p.Span, k-base)
			}
			s.add(j)
			prev = j
		}
		s.end()
		lo = hi
	}
	return s.result(), nil
}

// Add only the gap to the immediate predecessor. Bucket zero means
// no pending gap; a right endpoint is always at least index one.
func (s *scan) add(j int) {
	x := point{run: 1, owner: int32(s.base)}
	if d := j - s.prev; s.at != s.base && d < len(s.heads) {
		x.next = s.heads[d]
		s.heads[d] = int32(s.at)
	}
	s.points[s.at] = x
	s.prev = j
	s.at++
}

func (s *scan) end() {
	n := s.at - s.base
	if n == 0 {
		return
	}
	s.out.Occupied++
	q := &s.out.ByRadius[0]
	q.Records += int64(n)
	g := groupCount(n, s.p.Group)
	q.Groups += int64(g)
	q.Tail += int64(n - g*s.p.Group)
	s.points[s.base].remaining = int32(n)
	s.base = s.at
	// Charge clearing the buckets to this many new points. A segment
	// is never split across batches. The last batch may be smaller.
	if s.at >= len(s.heads)-1 {
		s.flush()
	}
}

func (s *scan) flush() {
	for gap, head := range s.heads {
		for i := head; i != 0; i = s.points[i].next {
			// The two components form adjacent intervals. Their outer
			// endpoints are the only lengths queried by future joins.
			a, b := s.points[i-1].run, s.points[i].run
			s.points[i-a].run = a + b
			s.points[i+b-1].run = a + b
			if a&b&1 == 0 {
				continue
			}
			n := &s.points[s.points[i].owner].remaining
			change := &s.out.ByRadius[gap]
			change.Records--
			if int(*n) == groupCount(int(*n), s.p.Group)*s.p.Group {
				change.Groups--
				change.Tail += int64(s.p.Group - 1)
			} else {
				change.Tail--
			}
			*n--
		}
		s.heads[gap] = 0
	}
	s.at, s.base = 0, 0
}

func (s *scan) result() Profile {
	if s.at != 0 {
		s.flush()
	}
	s.out.sum()
	return s.out
}

func (p Profile) sum() {
	for i := 1; i < len(p.ByRadius); i++ {
		prev := p.ByRadius[i-1]
		now := &p.ByRadius[i]
		now.Records += prev.Records
		now.Groups += prev.Groups
		now.Tail += prev.Tail
	}
}
