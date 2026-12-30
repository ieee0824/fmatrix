package factorgrid

// MergeTransposeDesign is an exact minimum reverse ratio for a split
// budget. Num/Den describes the forward ratio of this particular choice.
// The secondary objective is Splits. States counts visited prefixes,
// including the empty one. Trials counts considered degree transitions.
type MergeTransposeDesign struct {
	MergeDesign
	Cover          int
	States, Trials uint64
}

// At level h all complete groups have maximum proper prefix and
// suffix covers h. gap is h minus the last group's proper prefix
// cover, capped at 2. wide is 1 when the most recent full degree
// exceeds 2. At h=0 the prefix is empty, with gap=wide=0.
type coverMove struct {
	m, gap, wide int
	prev, b      int
	cost         uint64
}

func (x coverMove) finish(h int) int {
	if h == 0 {
		return 1
	}
	switch x.m {
	case 2:
		return max(1+h, 2*h-2+x.wide, 2*h-x.gap)
	case 3:
		return 2*h + max(0, 1-x.gap)
	default:
		return 2*h + 1
	}
}

func (x coverMove) extend(b, prev int, nextCost uint64) coverMove {
	v := coverMove{m: 1 + (x.m-1)/b, prev: prev, b: b, cost: nextCost}
	if b >= 3 {
		v.wide = 1
	}
	switch (x.m - 1) % b {
	case 0:
		v.gap = min(2, x.gap+1)
	case 1:
		v.gap = min(1, x.gap)
	}
	return v
}

// DesignMergeTranspose minimizes the sharp ratio for the reverse
// additions of an ordered schedule, subject to a total split budget
// and the same local table limit as DesignMergeSchedule. Ties favor
// the smaller total split count. Widths can be used directly with
// CompileMergeSchedule. It uses O(d^(3/4) log(d+1)) time and
// O(sqrt(d) log(d+1)) space on d active positions.
func DesignMergeTranspose(active int, splits uint64) (MergeTransposeDesign, error) {
	var z MergeTransposeDesign
	d := active
	if d < 0 || d > linearMax {
		return z, ErrShape
	}
	if d < 2 {
		z.Cover = 1
		z.MergeDesign = designFromWidths(d, nil, 0)
		return z, nil
	}
	if splits < uint64(d-1) {
		return z, ErrMergeLimit
	}
	index := newQuotientIndex(d)
	seen := make([]int, 6*(2*index.side+1))
	states := []coverMove{{m: d}}
	var best coverMove
	for start, h := 0, 0; start < len(states); h++ {
		end := len(states)
		for i := start; i < end; i++ {
			x := states[i]
			m := x.m
			for b := 2; b <= m && uint64(b)*uint64(b) <= uint64(linearMax); {
				n := 1 + (m-1)/b
				if x.cost+levelCost(m, b)+uint64(n-1) > splits {
					break
				}
				if n == 1 {
					z.Trials++
					c := x.finish(h)
					fee := x.cost + levelCost(m, b)
					if z.Cover == 0 || c < z.Cover || c == z.Cover && fee < best.cost {
						z.Cover = c
						best = coverMove{b: b, cost: fee, prev: i}
					}
					break
				}
				hi := (m - 1) / (n - 1)
				// Same quotient: degrees increase in cost and cannot improve
				// the full cover. Only a last group of size 1 or 2 can change
				// the new prefix deficit. These occur among the last two widths.
				for q := b; q <= hi; q = max(q+1, hi-1) {
					if uint64(q)*uint64(q) > uint64(linearMax) {
						break
					}
					z.Trials++
					cost := x.cost + levelCost(m, q)
					if cost+uint64(n-1) > splits {
						break
					}
					v := x.extend(q, i, cost)
					key := 6*index.id(n) + 2*v.gap + v.wide
					if at := seen[key]; at < end {
						seen[key] = len(states)
						states = append(states, v)
					} else if cost < states[at].cost {
						states[at] = v
					}
				}
				b = hi + 1
			}
		}
		start = end
	}
	if z.Cover == 0 {
		panic("lost binary schedule")
	}
	z.States = uint64(len(states))
	var degrees []int
	for u := best; u.b != 0; u = states[u.prev] {
		degrees = append(degrees, u.b)
	}
	for i, j := 0, len(degrees)-1; i < j; i, j = i+1, j-1 {
		degrees[i], degrees[j] = degrees[j], degrees[i]
	}
	z.MergeDesign = designFromWidths(d, degrees, best.cost)
	return z, nil
}
