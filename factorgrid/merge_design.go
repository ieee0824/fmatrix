package factorgrid

import "math/bits"

// MergeDesign is a schedule for exactly Active ordered leaves. Num/Den
// is that schedule's sharp addition ratio, before any rotations.
type MergeDesign struct {
	Active           int
	Degrees          []int
	Splits, Num, Den uint64
}

type levelMove struct {
	fee uint64
	b   int
}

func levelCost(m, b int) uint64 {
	a, r := uint64(b), uint64(m%b)
	return (uint64(m/b)*(a*a*a-a) + r*r*r - r) / 6
}

// q=m-1=floor((d-1)/P). Use q for the small quotients, and
// floor((d-1)/q) for the large ones. O(sqrt(d)) slots suffice.
type quotientIndex struct{ last, side int }

func newQuotientIndex(d int) quotientIndex {
	return quotientIndex{d - 1, 1 << ((bits.Len(uint(d-1)) + 1) / 2)}
}

func (z quotientIndex) id(m int) int {
	q := m - 1
	if q <= z.side {
		return q
	}
	return z.side + z.last/q
}

// The first level costs 1. Each later level costs 1 for a binary
// join and 2 otherwise, plus one for a final degree at least 7.
// The total is exactly the floor of the sharp ratio.
func levelWeight(bottom bool, m, b int) int {
	if bottom || b == 2 {
		return 1
	}
	if b == m && b >= 7 {
		return 3
	}
	return 2
}

type levelPlanner struct {
	d               int
	limit           uint64
	slots           quotientIndex
	memo            [][]levelMove
	groups, updates uint64
}

// Binary joins are cheapest and attain ceil(log2 m). Larger scores
// therefore cannot improve a complete design.
func (p *levelPlanner) minimum(m int) []levelMove {
	id := p.slots.id(m)
	if p.memo[id] != nil {
		return p.memo[id]
	}
	a := make([]levelMove, 1+bits.Len(uint(m-1)))
	for b := 2; b <= m && uint64(b)*uint64(b) <= uint64(linearMax); {
		p.groups++
		n := 1 + (m-1)/b
		fee := levelCost(m, b)
		if fee+uint64(n-1) > p.limit {
			break
		}
		t := levelWeight(m == p.d, m, b)
		for k, x := range p.minimum(n) {
			p.updates++
			j := k + t
			if j >= len(a) || x.b == 0 {
				continue
			}
			cost := x.fee + fee
			if cost <= p.limit && (a[j].b == 0 || a[j].fee > cost) {
				a[j] = levelMove{cost, b}
			}
		}
		if n == 1 {
			break
		}
		// Among widths with the same quotient, the smallest minimizes
		// both the level charge and the integer score.
		b = (m-1)/(n-1) + 1
	}
	p.memo[id] = a
	return a
}

func designFromWidths(d int, w []int, cost uint64) MergeDesign {
	a, b, e := MergeScheduleWorstRatio(d, w)
	if e != nil {
		panic("invalid schedule")
	}
	return MergeDesign{d, w, cost, a, b}
}

func newLevelPlanner(d int, splits uint64) levelPlanner {
	p := levelPlanner{d: d, limit: splits, slots: newQuotientIndex(d)}
	p.memo = make([][]levelMove, 2*p.slots.side+1)
	p.memo[0] = []levelMove{{b: 1}}
	return p
}

// DesignMergeSchedule minimizes the integer part of the sharp
// worst-case ratio over schedules within the split budget and local
// table limit. Among ties it minimizes Splits. The ratio is less
// than one above the best attainable ratio. The budget counts only
// split candidates, excluding input reads. Time O(d^(3/4) log(d+1)),
// space O(sqrt(d) log(d+1)).
func DesignMergeSchedule(active int, splits uint64) (MergeDesign, error) {
	d := active
	if d < 0 || d > linearMax {
		return MergeDesign{}, ErrShape
	}
	if d < 2 {
		return designFromWidths(d, nil, 0), nil
	}
	if splits < uint64(d-1) {
		return MergeDesign{}, ErrMergeLimit
	}
	p := newLevelPlanner(d, splits)
	a := p.minimum(d)
	k := 1
	for a[k].b == 0 {
		k++
	}
	cost := a[k].fee
	var w []int
	for m := d; m > 1; {
		b := p.minimum(m)[k].b
		w = append(w, b)
		k -= levelWeight(m == d, m, b)
		m = 1 + (m-1)/b
	}
	return designFromWidths(d, w, cost), nil
}
