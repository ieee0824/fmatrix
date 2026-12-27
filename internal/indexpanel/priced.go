//go:build !armprobe || translateprobe

package indexpanel

import (
	"cmp"
	"slices"
)

// ParentSearch describes the preprocessing effort and the minimum size
// of this particular translation grammar. Lower never exceeds that
// minimum. A proof about bytes does not imply a proof about the tie
// breaker unless the lower and upper addition counts also agree.
type ParentSearch struct {
	Bytes, Adds, Lower, LowerAdds int
	Inspected                     uint64
	Capped                        int
}

// PackPriced is like PackTranslated, but searches all earlier parents
// and lengths for the cheapest program. Period 1 allows one difference,
// 2 allows both one and two alternating differences. Set probes to -1 for
// the exact answer or a nonnegative limit per side, position and period.
// The budget limits visits after finding one globally longest parent.
// The returned plan computes the exact integer product for every limit.
func PackPriced(a []int8, m, k, period, probes int) (*TranslatePlan, ParentSearch, error) {
	if period < 1 || period > 2 || probes < -1 {
		return nil, ParentSearch{}, ErrShape
	}
	x, err := shiftRows(a, m, k)
	if err != nil {
		return nil, ParentSearch{}, err
	}
	choice, report := priceAll(x, period, probes)
	return shiftEncode(x, k, choice, report.Bytes), report, nil
}

// Position in the two positive streams of the suffix array. Negative
// sources are no cheaper than first-row anchors. An arbitrary longest
// match (of either sign) therefore dominates every negative candidate.
type priceIndex struct {
	longest []shiftMatch
	rank    []int32
	source  []int32 // ±(row+1), sign denotes the direction of reading
	common  []uint16
}

func (p *priceIndex) collect(sa, lcp []int32, m, h int) {
	p.rank = make([]int32, h-1)
	p.source = make([]int32, 0, 2*(h-1))
	p.common = make([]uint16, 0, 2*(h-1))
	v := 0
	for i, r := range sa {
		v = min(v, int(lcp[i]))
		s, j := int(r)/h, int(r)%h
		if j == h-1 || s&1 != 0 {
			continue
		}
		from := j + 1
		if s == 2 {
			from = j - m
		} else {
			p.rank[j] = int32(len(p.source))
		}
		p.source = append(p.source, int32(from))
		p.common = append(p.common, uint16(v))
		v = m
	}
}

// If a nonzero first child in a residue has never been seen, neither a
// zero-length anchor nor a free raw difference is possible. Returning
// the first occurrence also handles equal consecutive rows at step two.
func priceFirst(x []shiftMask) []uint16 {
	perm := make([]uint16, len(x))
	for i := range perm {
		perm[i] = uint16(i)
	}
	slices.SortFunc(perm, func(i, j uint16) int {
		if x[i][0] != x[j][0] {
			return cmp.Compare(x[i][0], x[j][0])
		}
		if x[i][1] != x[j][1] {
			return cmp.Compare(x[i][1], x[j][1])
		}
		return cmp.Compare(i, j)
	})
	first := make([]uint16, len(x))
	start := uint16(0)
	for j, i := range perm {
		if j == 0 || x[perm[j-1]] != x[i] {
			start = i
		}
		first[i] = start
	}
	return first
}

type priceSuffix struct {
	dp     []shiftPrice
	minima shiftMinima
}

func newPriceSuffix(m int) priceSuffix {
	return priceSuffix{dp: make([]shiftPrice, m+1), minima: shiftMinima{leaf: make([]uint64, 1+m/64)}}
}

// The cheapest endpoint through t+length. Insert t+2 only after
// processing period 2, so one minima index suffices for both periods.
func (p *priceSuffix) best(t, length int, base shiftPrice) (int, shiftPrice) {
	u := p.minima.end(t + length)
	base.adds += u - t
	return u - t, base.plus(p.dp[u])
}

type priceState struct {
	x            []shiftMask
	first        []uint16
	choice       []shiftMatch
	upper, lower priceSuffix
	report       ParentSearch
	limit        int
}

// All prefixes of the candidate longer than the step are legal. Its
// list prices do not change as it is shortened.
func (v *priceState) offer(t int, c shiftMatch) {
	c, price := shiftPriceOf(v.x, t, c, true)
	l := int(c.length)
	price.adds -= l
	n, z := v.upper.best(t, l, price)
	if z.less(v.upper.dp[t]) {
		c.length = uint16(n)
		v.choice[t] = c
		v.upper.dp[t] = z
	}
	if v.limit >= 0 {
		if _, k := v.lower.best(t, l, price); k.less(v.lower.dp[t]) {
			v.lower.dp[t] = k
		}
	}
}

func (v *priceState) search(p *priceIndex, t, h int) {
	c := p.longest[t]
	if c.length == 0 {
		return
	}
	c.flags |= byte(h-1) * shiftTwo
	v.offer(t, c)
	// For each direction in suffix order, successive common prefixes
	// with the target can only shrink. Charge the uninspected suffix of
	// the scan its minimum possible list length. This is a lower bound
	// even when no feasible parent actually has that price or length.
	least := 0
	for j := 0; j < h; j++ {
		if v.x[t+j] != (shiftMask{}) && int(v.first[t+j]) >= t {
			least++
		}
	}
	floor := shiftPrice{5 + h + least, least}
	for dir := -1; dir <= 1; dir += 2 {
		at := int(p.rank[t])
		reach := int(c.length)
		for checked := 0; ; checked++ {
			next := at + dir
			if next < 0 || next >= len(p.source) {
				break
			}
			reach = min(reach, h+int(p.common[max(at, next)]))
			if reach <= h {
				break
			}
			_, bound := v.upper.best(t, reach, floor)
			if !bound.less(v.upper.dp[t]) || checked == v.limit {
				if v.limit >= 0 {
					if checked == v.limit && bound.less(v.upper.dp[t]) {
						v.report.Capped++
					}
					if _, u := v.lower.best(t, reach, floor); u.less(v.lower.dp[t]) {
						v.lower.dp[t] = u
					}
				}
				break
			}
			at = next
			v.report.Inspected++
			label := int(p.source[at])
			from, l, flags := label-1, reach, byte(h-1)*shiftTwo
			if label < 0 {
				from = -label - 1
				flags |= shiftReverse
				if from >= t {
					continue
				}
			} else {
				l = min(l, t-from)
				if l <= h {
					continue
				}
			}
			v.offer(t, shiftMatch{uint16(from), uint16(l), flags})
		}
	}
}

func priceAll(x []shiftMask, period, limit int) ([]shiftMatch, ParentSearch) {
	m := len(x)
	state := priceState{x: x, first: priceFirst(x), choice: make([]shiftMatch, m), upper: newPriceSuffix(m), limit: limit}
	if limit >= 0 {
		state.lower = newPriceSuffix(m)
	}
	var idx [2]priceIndex
	for j := 0; j < period; j++ {
		idx[j].longest = shiftIndexed(x, j+1, true, &idx[j])
	}
	for t := m - 1; t >= 0; t-- {
		price := shiftLiteralPrice(x[t])
		state.choice[t].length = 1
		state.upper.dp[t] = price.plus(state.upper.dp[t+1])
		if limit >= 0 {
			state.lower.dp[t] = price.plus(state.lower.dp[t+1])
		}
		for h := period; h >= 1; h-- {
			if h == 1 && t+2 <= m {
				state.upper.minima.push(state.upper.dp, t+2)
				if limit >= 0 {
					state.lower.minima.push(state.lower.dp, t+2)
				}
			}
			state.search(&idx[h-1], t, h)
		}
	}
	lo, hi := state.upper.dp[0], state.upper.dp[0]
	if limit >= 0 {
		lo = state.lower.dp[0]
	}
	state.report.Bytes, state.report.Adds = hi.size, hi.adds
	state.report.Lower, state.report.LowerAdds = lo.size, lo.adds
	return state.choice, state.report
}
