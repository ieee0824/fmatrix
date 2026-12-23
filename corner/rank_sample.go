package corner

import (
	"errors"
	"math"
	"math/bits"
	"slices"
)

// ErrSample means that a rank sample count, drawn index, or sampling
// population is outside the supported range.
var ErrSample = errors.New("corner: invalid rank sample or population")

// RankSample contains exact incidence counts and observations from
// uniform sampling of the centers, not of output cells or overlaps.
// Steps counts chain traversal only, saturating at MaxUint64.
type RankSample struct {
	Incidence
	Draws, Optional, OddHeads int
	Steps                     uint64
}

// Estimate is unbiased before floating-point rounding for independent
// uniform draws with replacement. RankBounds remains deterministic.
func (s RankSample) Estimate() float64 {
	if s.Draws == 0 {
		return 0
	}
	h := float64(s.Left + s.Right)
	return h * (1 - 0.5*(float64(s.Optional)+float64(s.OddHeads))/float64(s.Draws))
}

// Count just the latest opening in each opposite owner. Intervals
// that have already ended must remain until the next opening.
type latestTree []int

func (t latestTree) add(i, delta int) {
	for ; i <= len(t); i += i & -i {
		t[i-1] += delta
	}
}
func (t latestTree) before(stop int) (n int) {
	for ; stop > 0; stop &= stop - 1 {
		n += t[stop-1]
	}
	return
}

// index returns the zero-based position of the kth one (k starts at 1).
func (t latestTree) index(k int) int {
	i := 0
	for jump := 1 << (bits.Len(uint(len(t))) - 1); jump > 0; jump >>= 1 {
		j := i + jump
		if j <= len(t) && t[j-1] < k {
			k -= t[j-1]
			i = j
		}
	}
	return i
}

// Scan centers x by end, and opposite y by start. At the moment x
// closes, the last opening in each owner before x.to identifies that
// owner's star if and only if it also satisfies the lower bound.
// The same opening cannot give two ranks for a single x.
func selectCenters(x []level, xe []int, y []level, ties bool, last []int, tree latestTree, tickets []uint64, offset uint64, visit func(int, int)) []uint64 {
	clear(last)
	clear(tree)
	at, count := 0, 0
	for _, i := range xe {
		if len(tickets) == 0 {
			break
		}
		for at < len(y) && y[at].from < x[i].to {
			id := y[at].owner
			if last[id] != 0 {
				tree.add(last[id], -1)
			} else {
				count++
			}
			at++
			last[id] = at
			tree.add(at, 1)
		}
		t := x[i].from
		if !ties {
			t++
		} // from < k <= MaxInt32
		start, _ := slices.BinarySearchFunc(y[:at], t, func(e level, v int32) int { return int(e.from - v) })
		before := tree.before(start)
		end := offset + uint64(count-before)
		for len(tickets) > 0 && tickets[0] < end {
			j := tree.index(before + int(tickets[0]-offset) + 1)
			visit(i, j)
			tickets = tickets[1:]
		}
		offset = end
	}
	return tickets
}

func (s *RankSample) record(c chainScore) {
	s.Draws++
	if c.optional {
		s.Optional++
	}
	if c.oddHead {
		s.OddHeads++
	}
	s.Steps = addCount(s.Steps, c.steps)
}

// SampleRank estimates the number of mixed products in StarPlan. Pass
// a uniform bounded generator, e.g. a math/rand/v2 Rand's Uint64N.
// No randomness is required for an empty overlap graph. For z input
// changes and s samples the expected cost is O((z+s)log(z+s)+m+n)
// with O(z+s+m+n) words. This is a diagnostic, never an approximate Mul.
func SampleRank(a, b *Matrix, samples int, draw func(uint64) uint64) (RankSample, error) {
	var s RankSample
	if err := compatible(a, b); err != nil {
		return s, err
	}
	if samples < 1 || samples > math.MaxInt/8 {
		return s, ErrSample
	}
	if len(a.data) == 0 || len(b.data) == 0 {
		return s, nil
	}
	x, xe := levels(timeOrder(a.data, a.n), a.m, a.n)
	y, ye := levels(b.data, b.n, a.n)
	last := make([]int, max(a.m, b.n))
	tree := make(suffixes, max(len(x), len(y)))
	s.Incidence = incidence(x, xe, y, ye, last, tree)
	if math.MaxUint64-s.Left <= s.Right {
		return RankSample{}, ErrSample
	}
	h := s.Left + s.Right
	if h == 0 {
		return s, nil
	}
	if draw == nil {
		return RankSample{}, ErrSample
	}
	tickets := make([]uint64, samples)
	for i := range tickets {
		tickets[i] = draw(h)
		if tickets[i] >= h {
			return RankSample{}, ErrSample
		}
	}
	slices.Sort(tickets)
	l, r := linkIntervals(x, last), linkIntervals(y, last)
	if tickets[0] < s.Left {
		tickets = selectCenters(x, xe, y, true, last, latestTree(tree[:len(y)]), tickets, 0, func(i, j int) { s.record(scoreCenter(l, r, i, j, true)) })
	}
	if len(tickets) != 0 {
		selectCenters(y, ye, x, false, last, latestTree(tree[:len(x)]), tickets, s.Left, func(i, j int) { s.record(scoreCenter(r, l, i, j, false)) })
	}
	if s.Draws != samples {
		return RankSample{}, ErrSample
	}
	return s, nil
}
