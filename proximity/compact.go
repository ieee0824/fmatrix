package proximity

import "math"

// Each pending boundary has a strictly smaller gap than the one
// before it and the parity of the component immediately to its left.
type boundary struct {
	gap int32
	odd bool
}

// One event coalesces all reductions with the same radius and segment.
// The first event of a segment also stores its running record count.
type event struct {
	discount, owner, next, remaining int32
}

type compact struct {
	p                        Policy
	out                      Profile
	heads                    []int32
	events                   []event
	stack                    []boundary
	at, base, prev, n, depth int
}

func makeCompact(m, k, limit int, p Policy) (*compact, error) {
	if invalid(m, k, p) {
		return nil, ErrShape
	}
	p.Span = min(p.Span, k)
	d := min(p.Span-1, p.Radius)
	capacity := min(int64(limit/2), 2*int64(d))
	if capacity > math.MaxInt32 || capacity > math.MaxInt/16 {
		return nil, ErrShape
	}
	return &compact{
		p: p, out: Profile{Segments: int64(m) * int64(1+(k-1)/p.Span), ByRadius: make([]Count, p.Radius+1)},
		heads: make([]int32, d+1), events: make([]event, int(capacity)), stack: make([]boundary, min(limit, d)),
	}, nil
}

// CompactDense computes the same answer as Dense in O(m*k + Radius)
// time with O(Radius + 1) total storage. It never stores all the gaps
// in a long row, even if every position is nonzero.
func CompactDense(a []int8, m, k int, p Policy) (Profile, error) {
	if k <= 0 || len(a)/k != m || len(a)%k != 0 {
		return Profile{}, ErrShape
	}
	s, err := makeCompact(m, k, len(a), p)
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

// CompactSparse computes the same answer as Sparse. Given z sorted
// column positions and m cumulative ends, it takes O(z+m+Radius) time
// and O(Radius+1) storage including the returned profile.
func CompactSparse(columns, ends []int, k int, p Policy) (Profile, error) {
	if len(ends) == 0 || ends[len(ends)-1] != len(columns) {
		return Profile{}, ErrShape
	}
	s, err := makeCompact(len(ends), k, len(columns), p)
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

func (s *compact) add(j int) {
	if s.n != 0 {
		d := j - s.prev
		odd := s.finish(d)
		if d < len(s.heads) {
			s.stack[s.depth] = boundary{int32(d), odd}
			s.depth++
		}
	}
	s.prev = j
	s.n++
}

// A new gap d closes every pending gap <= d. Both adjacent runs
// are then complete at that threshold: the next boundary on either
// side is at least as large. Equal gaps are joined from left to right.
func (s *compact) finish(d int) bool {
	odd := true
	for s.depth > 0 {
		top := s.stack[s.depth-1]
		if int(top.gap) > d {
			break
		}
		s.depth--
		if odd && top.odd {
			s.reduce(top.gap)
		}
		odd = odd != top.odd
	}
	return odd
}

func (s *compact) reduce(d int32) {
	top := s.heads[d] // one-based index
	if int(top) > s.base {
		s.events[top-1].discount++
		return
	}
	s.events[s.at] = event{discount: 1, owner: int32(s.base), next: top}
	s.at++
	s.heads[d] = int32(s.at)
}

func groupCount(n, group int) int {
	if group == 8 {
		return n >> 3
	}
	return n / group
}

func (s *compact) end() {
	if s.n == 0 {
		return
	}
	s.finish(len(s.heads))
	s.out.Occupied++
	q := &s.out.ByRadius[0]
	g := groupCount(s.n, s.p.Group)
	q.Records += int64(s.n)
	q.Groups += int64(g)
	q.Tail += int64(s.n - g*s.p.Group)
	if s.at > s.base {
		s.events[s.base].remaining = int32(s.n)
		s.base = s.at
		// At most d distinct reductions per segment. Starting it with
		// fewer than d pending events guarantees a capacity of 2*d.
		if s.at >= len(s.heads)-1 {
			s.flush()
		}
	}
	s.n = 0
}

func (s *compact) flush() {
	for d, head := range s.heads {
		for head != 0 {
			e := s.events[head-1]
			remaining := &s.events[e.owner].remaining
			x, y := int(*remaining), int(*remaining-e.discount)
			drop := groupCount(x, s.p.Group) - groupCount(y, s.p.Group)
			delta := &s.out.ByRadius[d]
			delta.Records -= int64(e.discount)
			delta.Groups -= int64(drop)
			delta.Tail += int64(drop*s.p.Group) - int64(e.discount)
			*remaining = int32(y)
			head = e.next
		}
		s.heads[d] = 0
	}
	s.at, s.base = 0, 0
}

func (s *compact) result() Profile {
	if s.at != 0 {
		s.flush()
	}
	s.out.sum()
	return s.out
}
