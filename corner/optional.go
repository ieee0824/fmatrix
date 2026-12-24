package corner

import (
	"math"
	"slices"
)

// A point is a child with start index lo, end t, and hi == 0.
// A query asks how many earlier points have lo <= index < hi and
// end > t. The initial order handles the remaining coordinate:
// the previous start of the child must precede the parent's start.
type optionalEvent struct {
	lo, hi int
	t      int32
}

// The tree is empty both on entry and on return. Recursion sorts
// each half by decreasing end, then accounts for left-to-right pairs.
// Each update and range count takes logarithmic time.
func optionalPairs(events, buf []optionalEvent, tree latestTree) uint64 {
	var total uint64
	if len(events) <= 24 {
		for i, e := range events {
			if e.hi != 0 {
				for _, p := range events[:i] {
					if p.hi == 0 && p.lo >= e.lo && p.lo < e.hi && p.t > e.t {
						total++
					}
				}
			}
			// Sorting the earlier prefix has no effect on later queries.
			j := i
			for j > 0 && events[j-1].t < e.t {
				events[j] = events[j-1]
				j--
			}
			events[j] = e
		}
		return total
	}
	mid := len(events) / 2
	a, b := events[:mid], events[mid:]
	total = optionalPairs(a, buf[:mid], tree) + optionalPairs(b, buf[mid:], tree)
	i := 0
	for _, q := range b {
		if q.hi == 0 {
			continue
		}
		for i < len(a) && a[i].t > q.t {
			if a[i].hi == 0 {
				tree.add(a[i].lo+1, 1)
			}
			i++
		}
		total += uint64(tree.before(q.hi) - tree.before(q.lo))
	}
	for _, p := range a[:i] {
		if p.hi == 0 {
			tree.add(p.lo+1, -1)
		}
	}
	i, j := 0, 0
	for at := range events {
		if j == len(b) || i < len(a) && a[i].t >= b[j].t {
			buf[at] = a[i]
			i++
		} else {
			buf[at] = b[j]
			j++
		}
	}
	copy(events, buf)
	return total
}

func firstOpening(y []linkedInterval, start int32) int {
	i, _ := slices.BinarySearchFunc(y, start, func(x linkedInterval, t int32) int { return int(x.from - t) })
	return i
}

func countGaps(x, y []linkedInterval, tie bool, events, buf []optionalEvent, tree latestTree) uint64 {
	events = events[:0]
	for i := range y {
		if y[i].prev < 0 {
			events = append(events, optionalEvent{i, 0, y[i].to})
		}
	}
	lo := 0
	for i := range x {
		e := &x[i]
		if e.next < 0 || x[e.next].from == e.to {
			continue
		}
		t := e.from
		if !tie {
			t++
		}
		for lo < len(y) && y[lo].from < t {
			j := y[lo].next
			if j >= 0 {
				events = append(events, optionalEvent{j, 0, y[j].to})
			}
			lo++
		}
		hi := firstOpening(y, e.to)
		if lo < hi {
			events = append(events, optionalEvent{lo, hi, x[e.next].from})
		}
	}
	return optionalPairs(events, buf[:len(events)], tree)
}

// For consecutive parent intervals [a,b), [b,d), a child with start
// s and previous start p is the only child and continues the path
// iff p < a <= s < b < end. At b keep openings with s < b < end.
// Two suffix updates implement [p+1,s] without a second tree.
func countTouching(x, y []linkedInterval, xe, ye []int, tie bool, tree suffixes) uint64 {
	clear(tree)
	var total uint64
	lo, hi := 0, 0
	for _, i := range xe {
		e := &x[i]
		if e.next < 0 || x[e.next].from != e.to {
			continue
		}
		for hi < len(y) && y[hi].from < e.to {
			tree.add(hi+1, 1)
			tree.add(y[hi].prev+1, -1)
			hi++
		}
		for lo < len(ye) && y[ye[lo]].to <= e.to {
			j := ye[lo]
			tree.add(j+1, -1)
			tree.add(y[j].prev+1, 1)
			lo++
		}
		t := e.from
		if !tie {
			t++
		}
		total += uint64(tree.after(firstOpening(y[:hi], t)))
	}
	return total
}

func optionalTypes(x []linkedInterval) (touch, gap int) {
	for i := range x {
		j := x[i].next
		if j < 0 {
			continue
		}
		if x[i].to == x[j].from {
			touch++
		} else {
			gap++
		}
	}
	return
}

// CountOptional returns incidence and length-one window counts. No
// output entry, individual overlap, or owner pair needs to be listed.
// With z changes the bound is O(z log^2(z+1)+m+n) time and O(z+m+n)
// words. If no owner has internal gaps, only one logarithm is needed.
func CountOptional(a, b *Matrix) (Incidence, Window, error) {
	var stats Incidence
	var w Window
	if err := compatible(a, b); err != nil {
		return stats, w, err
	}
	if len(a.data) == 0 || len(b.data) == 0 {
		return stats, w, nil
	}
	x, xe := levels(timeOrder(a.data, a.n), a.m, a.n)
	y, ye := levels(b.data, b.n, a.n)
	last := make([]int, max(a.m, b.n))
	tree := make(suffixes, max(len(x), len(y)))
	stats = incidence(x, xe, y, ye, last, tree)
	if math.MaxUint64-stats.Left <= stats.Right {
		return stats, w, ErrWindow
	}
	if stats.Left == 0 || stats.Right == 0 {
		return stats, w, nil
	}
	l, r := linkIntervals(x, last), linkIntervals(y, last)
	lt, lg := optionalTypes(l)
	rt, rg := optionalTypes(r)
	if lt > 0 {
		w.Left = countTouching(l, r, xe, ye, true, tree[:len(r)])
	}
	if rt > 0 {
		w.Right = countTouching(r, l, ye, xe, false, tree[:len(l)])
	}
	size := 0
	if lg != 0 {
		size = lg + len(r)
	}
	if rg != 0 {
		size = max(size, rg+len(l))
	}
	if size != 0 {
		events, buf := make([]optionalEvent, size), make([]optionalEvent, size)
		clear(tree)
		if lg > 0 {
			w.Left += countGaps(l, r, true, events, buf, latestTree(tree[:len(r)]))
		}
		if rg > 0 {
			w.Right += countGaps(r, l, false, events, buf, latestTree(tree[:len(l)]))
		}
	}
	return stats, w, nil
}
