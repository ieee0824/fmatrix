package orbit

import (
	"container/heap"
	"sort"
)

type sharedPoint struct {
	x            uint64
	count, first int
}

// All ties after the two approximation criteria use first occurrence
// in the original group. Reversing an edge can negate its entire list,
// but cannot change the chosen positions or their actual price.
func (b *sharedBuilder) chooseShared(n int) uint64 {
	ids := b.modeIDs[:n]
	for i := range ids {
		ids[i] = i
	}
	b.sort(ids)
	q := b.points[:0]
	for i := 0; i < n; {
		x := b.keys[ids[i]]
		j := i + 1
		for j < n && b.keys[ids[j]] == x {
			j++
		}
		q = append(q, sharedPoint{x, j - i, ids[i]})
		i = j
	}
	b.points = q
	d := len(q)
	best := q[0]
	neighbors := -1
	for i, p := range q {
		r := 0
		if q[(i+d-1)%d].x == p.x-1 {
			r++
		}
		if q[(i+1)%d].x == p.x+1 {
			r++
		}
		if p.count > best.count || p.count == best.count &&
			(r > neighbors || r == neighbors && p.first < best.first) {
			best, neighbors = p, r
		}
	}
	if d > b.limit || d <= 2 {
		return best.x
	}
	return b.exactShared(q)
}

// An exact center maximizes f(c)+[c in S]+[either unit neighbor]
// plus the number of unordered distinct pairs with sum 2c.
// Scan all support values first (temporarily crediting zero pairs),
// then both centers of every nonempty even sum. The largest score
// encountered equals the true maximum even when a support value's
// score is increased later. No quadratic map of sums is needed.
func (b *sharedBuilder) exactShared(q []sharedPoint) uint64 {
	d := len(q)
	var center uint64
	score := -1
	consider := func(c uint64, pairs int) {
		i := sort.Search(d, func(i int) bool { return q[i].x >= c })
		s := pairs
		next := i
		if i < d && q[i].x == c {
			s += q[i].count + 1
			next++
		}
		if q[(i+d-1)%d].x == c-1 || q[next%d].x == c+1 {
			s++
		}
		if s > score {
			center, score = c, s
		}
	}
	for _, p := range q {
		consider(p.x, 0)
	}
	// For each x, the sums x+y for larger y are monotone except
	// for at most one wrap. Split there and drop odd sums.
	h := &b.streams
	*h = (*h)[:0]
	for i, p := range q {
		cut := sort.Search(d, func(j int) bool { return p.x+q[j].x < p.x })
		cut = max(i+1, cut)
		left := sharedStream{x: p.x, next: i + 1, end: cut}
		right := sharedStream{x: p.x, next: cut, end: d}
		if left.advance(q) {
			*h = append(*h, left)
		}
		if right.advance(q) {
			*h = append(*h, right)
		}
	}
	heap.Init(h)
	for len(*h) != 0 {
		sum, pairs := (*h)[0].sum, 0
		for len(*h) != 0 && (*h)[0].sum == sum {
			pairs++
			if (*h)[0].advance(q) {
				heap.Fix(h, 0)
			} else {
				heap.Pop(h)
			}
		}
		consider(sum>>1, pairs)
		consider((sum>>1)+(uint64(1)<<63), pairs)
	}
	return center
}

type sharedStream struct {
	x, sum    uint64
	next, end int
}

func (s *sharedStream) advance(q []sharedPoint) bool {
	for s.next < s.end {
		s.sum = s.x + q[s.next].x
		s.next++
		if s.sum&1 == 0 {
			return true
		}
	}
	return false
}

type sharedStreams []sharedStream

func (h sharedStreams) Len() int           { return len(h) }
func (h sharedStreams) Less(i, j int) bool { return h[i].sum < h[j].sum }
func (h sharedStreams) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *sharedStreams) Push(v any)        { *h = append(*h, v.(sharedStream)) }
func (h *sharedStreams) Pop() any {
	old := *h
	n := len(old) - 1
	*h = old[:n]
	return old[n]
}
