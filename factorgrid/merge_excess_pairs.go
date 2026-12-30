package factorgrid

import "slices"

// A type consists of consecutive nonzeros including their positions
// and coefficients. Its occurrences are consecutive in both scans.
type excessPair struct{ i, j, start, rev, count int }
type pairHistories struct {
	d           int
	groups      []excessPair
	leftH, mate []int
	rightH      mergeMax
}

func scanExcessPairs(d, r int, e []mergeEntry) pairHistories {
	a := pairHistories{d: d}
	rank, owner := make([]int, len(e)), make([]int, len(e))
	mergeScan(d, r, e, false, nil, nil, func(id, prev, h int, _ bool) {
		if prev < 0 {
			return
		}
		i, j := e[prev].leaf, e[id].leaf
		if h > i {
			a.groups = append(a.groups, excessPair{i: i, j: j, start: len(a.leftH)})
		}
		g := len(a.groups) - 1
		a.groups[g].count++
		rank[id], owner[id] = len(a.leftH), g
		a.leftH = append(a.leftH, h)
	})
	diff := make([]int, 0, len(a.leftH))
	a.mate = make([]int, 0, len(a.leftH))
	mergeScan(d, r, e, true, nil, nil, func(id, prev, h int, _ bool) {
		if prev < 0 {
			return
		}
		// In the reverse direction prev is the original RIGHT entry.
		g := owner[prev]
		if h > d-1-e[prev].leaf {
			a.groups[g].rev = len(diff)
		}
		a.mate = append(a.mate, rank[prev])
		diff = append(diff, h)
	})
	a.rightH = newMergeMax(diff)
	return a
}

type excessEvent struct{ id, next int }
type excessSchedule struct {
	head   []int
	events []excessEvent
}

func (a pairHistories) schedule() excessSchedule {
	s := excessSchedule{head: make([]int, a.d)}
	add := func(l, g int) {
		s.events = append(s.events, excessEvent{g, s.head[l]})
		s.head[l] = len(s.events)
	}
	for g, v := range a.groups {
		if v.count == 1 {
			continue
		}
		add(v.i, g)
		for _, h := range a.leftH[v.start+1 : v.start+v.count] {
			if h > 0 {
				add(h-1, g)
			}
		}
	}
	return s
}

type excessScratch struct{ class, last, tmp, limit []int }

func newExcessScratch(a pairHistories, K int) excessScratch {
	n := 0
	for _, v := range a.groups {
		n = max(n, v.count)
	}
	return excessScratch{make([]int, n), make([]int, K), make([]int, 0, n), make([]int, K)}
}

// A limit x costs one at the first right endpoint > x. Return true
// when the first K charges all occur immediately after j. Decreasing
// the left endpoint can no longer change any of the retained prices.
func (s *excessScratch) limits(a pairHistories, v excessPair, l int) bool {
	c := 0
	for n := 0; n < v.count; n++ {
		if n != 0 && a.leftH[v.start+n] > l {
			c++
			if c == len(s.limit) {
				for i := range s.limit {
					s.limit[i] = v.j
				}
				return true
			}
		}
		s.class[n] = c
	}
	clear(s.last[:c+1])
	s.tmp = s.tmp[:0]
	for u := v.rev; u < v.rev+v.count; u++ {
		code := s.class[a.mate[u]-v.start]
		prev := s.last[code]
		s.last[code] = u + 1
		if prev == 0 {
			if u != v.rev {
				s.tmp = append(s.tmp, v.j)
			}
		} else if h := a.rightH.get(prev, u+1); h != 0 {
			s.tmp = append(s.tmp, a.d-h)
		}
	}
	slices.Sort(s.tmp)
	n := copy(s.limit, s.tmp)
	for i := n; i < len(s.limit); i++ {
		s.limit[i] = a.d
	}
	return false
}
