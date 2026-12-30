package factorgrid

import "slices"

// MergeDesignBounds encloses the minimum sharp ratio over schedules
// with the given split and table budgets. The upper bound is realized
// by the schedule returned. States counts nonterminal prefix classes
// after filtering by the optimal integer part.
type MergeDesignBounds struct {
	MergeDesign
	LowerNum, LowerDen  uint64
	States, Transitions uint64
}

// Exact certifies the optimal ratio. It need not be the cheapest
// schedule among all ties.
func (a MergeDesignBounds) Exact() bool {
	x, y := levelFraction{a.LowerNum, a.LowerDen}, levelFraction{a.Num, a.Den}
	return x.r != 0 && y.r != 0 && !x.less(y) && !y.less(x)
}

type levelClass struct {
	left int
	u, v uint64
}
type levelPrefix struct {
	parent        *levelPrefix
	charge        uint64
	width, left   int
	chosen, upper levelExposure
}
type levelBucket struct {
	order []*levelPrefix
	index map[levelClass]int
}

func (a levelFraction) floorAt(scale uint64) uint64 { return a.n * scale / a.r }

// Rounded deficits propagate exactly. Follow the cheapest real path
// and two separate componentwise maxima for the lower certificate.
// The maxima need not come from the same path.
func (a *levelBucket) put(x levelPrefix, scale uint64) {
	k := levelClass{x.left, x.chosen.c.floorAt(scale), x.chosen.z.floorAt(scale)}
	if a.index == nil {
		a.index = make(map[levelClass]int)
	}
	i, ok := a.index[k]
	if !ok {
		a.index[k] = len(a.order)
		a.order = append(a.order, &x)
		return
	}
	p := a.order[i]
	if p.upper.c.less(x.upper.c) {
		p.upper.c = x.upper.c
	}
	if p.upper.z.less(x.upper.z) {
		p.upper.z = x.upper.z
	}
	if p.charge > x.charge {
		x.upper = p.upper
		*p = x
	}
}

// RefineMergeSchedule returns a schedule whose sharp worst ratio
// is less than 1/subdivisions above the best allowed ratio. It also
// proves a lower bound with the same additive precision. For splits
// <= C*d and L=subdivisions, time is O_C(d^(3/4) log(d+1) (1+L)^2)
// expected, space O(sqrt(d) log(d+1) (1+L)^2). L must be positive
// and at most the dimension limit.
func RefineMergeSchedule(active int, splits uint64, subdivisions int) (MergeDesignBounds, error) {
	var ans MergeDesignBounds
	d := active
	if d < 0 || d > linearMax || subdivisions < 1 || subdivisions > linearMax {
		return ans, ErrShape
	}
	if d < 2 {
		ans.MergeDesign = designFromWidths(d, nil, 0)
		ans.LowerNum, ans.LowerDen = 1, 1
		return ans, nil
	}
	if splits < uint64(d-1) {
		return ans, ErrMergeLimit
	}
	a := newLevelPlanner(d, splits)
	pre := a.minimum(d)
	target := 1
	for pre[target].b == 0 {
		target++
	}
	bins := make([]levelBucket, len(a.memo))
	L := uint64(subdivisions)
	bins[a.slots.id(d)].put(levelPrefix{left: target, chosen: firstExposure(), upper: firstExposure()}, L)
	var best, lower levelFraction
	var final levelPrefix
	// Descending quotients are a topological ordering. A prefix
	// cannot change after its own bucket has been processed.
	for u := 1; u < d; {
		m := 1 + (d-1)/u
		u = (d-1)/(m-1) + 1
		list := bins[a.slots.id(m)].order
		ans.States += uint64(len(list))
		for _, q := range list {
			for b := 2; b <= m && uint64(b)*uint64(b) <= uint64(linearMax); b++ {
				ans.Transitions++
				n := 1 + (m-1)/b
				bill := q.charge + levelCost(m, b)
				if bill+uint64(n-1) > splits {
					break
				}
				j := q.left - levelWeight(m == d, m, b)
				if j < 0 {
					continue
				}
				future := a.minimum(n)
				if j >= len(future) || future[j].b == 0 || bill+future[j].fee > splits {
					continue
				}
				x := levelPrefix{parent: q, charge: bill, width: b, left: j, chosen: q.chosen, upper: q.upper}
				if n > 1 {
					if m != d {
						t := 1 + (m-1)%b
						x.chosen = x.chosen.join(b, t)
						x.upper = x.upper.join(b, t)
					}
					bins[a.slots.id(n)].put(x, L)
					continue
				}
				v, w := levelFraction{1, 1}, levelFraction{1, 1}
				if m != d {
					v, w = q.chosen.root(m), q.upper.root(m)
				}
				if best.r == 0 || v.less(best) || !best.less(v) && bill < final.charge {
					best, final = v, x
				}
				if lower.r == 0 || w.less(lower) {
					lower = w
				}
			}
		}
	}
	if best.r == 0 {
		panic("no feasible design")
	}
	var widths []int
	for p := &final; p.parent != nil; p = p.parent {
		widths = append(widths, p.width)
	}
	slices.Reverse(widths)
	ans.MergeDesign = MergeDesign{d, widths, final.charge, best.n, best.r}
	ans.LowerNum, ans.LowerDen = lower.n, lower.r
	return ans, nil
}
