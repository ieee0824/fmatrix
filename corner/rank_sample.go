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
// uniform or stratified sampling of centers.
// Steps counts chain traversal only, saturating at MaxUint64.
type RankSample struct {
	Incidence
	Draws, Optional int
	OddHeads        int // odd runs charged to their first center
	OddFollowers    int // BalancedRank charges the following center instead
	Steps           uint64
	Census          bool // StratifiedRank visited all centers exactly once
}

// Estimate is unbiased before floating-point rounding for independent
// uniform draws in either design. RankBounds remains deterministic.
func (s RankSample) Estimate() float64 {
	penalty := uint64(s.Optional) + uint64(s.OddHeads) + uint64(s.OddFollowers)
	if s.Census {
		return float64(s.Left + s.Right - penalty/2)
	}
	if s.Draws == 0 {
		return 0
	}
	h := float64(s.Left + s.Right)
	return h * (1 - 0.5*float64(penalty)/float64(s.Draws))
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
func selectCenters(x []level, xe []int, y []level, ties bool, last []int, tree latestTree, tickets *ticketStream, offset uint64, visit func(int, int)) {
	clear(last)
	clear(tree)
	at, count := 0, 0
	for _, i := range xe {
		if tickets.done == tickets.count {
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
		for tickets.done < tickets.count && tickets.current < end {
			j := tree.index(before + int(tickets.current-offset) + 1)
			visit(i, j)
			tickets.done++
			tickets.advance()
		}
		offset = end
	}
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
	return sampleRank(a, b, samples, draw, uniformDesign)
}

type rankDesign uint8

const (
	uniformDesign rankDesign = iota
	stratifiedDesign
	balancedDesign
)

func sampleRank(a, b *Matrix, samples int, draw func(uint64) uint64, design rankDesign) (RankSample, error) {
	stratify := design != uniformDesign
	var s RankSample
	if err := compatible(a, b); err != nil {
		return s, err
	}
	if samples < 1 || !stratify && samples > math.MaxInt/8 {
		return s, ErrSample
	}
	s.Census = stratify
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
	tickets, err := makeTickets(h, samples, draw, stratify)
	if err != nil {
		return RankSample{}, err
	}
	s.Census = stratify && tickets.count == h
	l, r := linkIntervals(x, last), linkIntervals(y, last)
	if design == balancedDesign {
		if tickets.current < s.Left {
			selectFirst(x, xe, y, true, last, latestTree(tree[:len(x)]), &tickets, 0, func(i, j int) { s.recordBack(backwardScore(l, r, i, j, true)) })
		}
		if tickets.done < tickets.count {
			selectFirst(y, ye, x, false, last, latestTree(tree[:len(y)]), &tickets, s.Left, func(i, j int) { s.recordBack(backwardScore(r, l, i, j, false)) })
		}
	} else {
		if tickets.current < s.Left {
			selectCenters(x, xe, y, true, last, latestTree(tree[:len(y)]), &tickets, 0, func(i, j int) { s.record(scoreCenter(l, r, i, j, true)) })
		}
		if tickets.done < tickets.count {
			selectCenters(y, ye, x, false, last, latestTree(tree[:len(x)]), &tickets, s.Left, func(i, j int) { s.record(scoreCenter(r, l, i, j, false)) })
		}
	}
	if tickets.bad || uint64(s.Draws) != tickets.count {
		return RankSample{}, ErrSample
	}
	return s, nil
}
