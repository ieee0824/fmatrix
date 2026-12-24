package corner

import (
	"math/bits"
	"slices"
)

// A streaming, sorted sequence of tickets. A plain sample stores and
// sorts them all. Stratification generates the next one on demand.
type ticketStream struct {
	list                    []uint64
	population, count, done uint64
	current                 uint64
	draw                    func(uint64) uint64
	bad                     bool
}

func (t *ticketStream) advance() {
	if t.done == t.count {
		return
	}
	switch {
	case t.list != nil:
		t.current = t.list[t.done]
	case t.count == t.population:
		t.current = t.done
	default:
		u := t.draw(t.population)
		if u >= t.population {
			t.bad = true
			t.count = t.done
			return
		}
		t.current = stratumIndex(t.done, t.population, t.count, u)
	}

}

// There are count * h elementary points. The ith stratum contains
// [i*h, i*h+h), and every ticket corresponds to exactly count points.
// The intermediate product may exceed 64 bits even when all indices fit.
func stratumIndex(i, h, count, u uint64) uint64 {
	hi, lo := bits.Mul64(i, h)
	lo, carry := bits.Add64(lo, u, 0)
	hi += carry
	if count&(count-1) == 0 {
		d := uint(bits.TrailingZeros64(count))
		return lo>>d | hi<<(64-d)
	}
	q, _ := bits.Div64(hi, lo, count)
	return q
}

func makeTickets(h uint64, n int, draw func(uint64) uint64, stratify bool) (ticketStream, error) {
	t := ticketStream{population: h, count: uint64(n), draw: draw}
	if stratify && h <= t.count {
		t.count = h
	} else if draw == nil {
		return ticketStream{}, ErrSample
	}
	if !stratify {
		t.list = make([]uint64, n)
		for i := range t.list {
			t.list[i] = draw(h)
			if t.list[i] >= h {
				return ticketStream{}, ErrSample
			}
		}
		slices.Sort(t.list)
	}
	t.advance()
	return t, nil
}

// StratifiedRank samples once in each equal-width stratum, using no
// ticket array. At most budget centers are inspected as samples. If
// all centers fit, they are enumerated once without calling draw.
// Otherwise use independent uniform integer draws in [0,h), where h
// is the center count supplied to draw. Additional space O(z+m+n).
func StratifiedRank(a, b *Matrix, budget int, draw func(uint64) uint64) (RankSample, error) {
	return sampleRank(a, b, budget, draw, stratifiedDesign)
}
