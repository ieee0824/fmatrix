//go:build armprobe || chainbench

package blockdot

// The union of eligible neighboring pairs can be too large: two
// overlapping pairs with different partners need not form a triple.
// A shared support can always be tiled by adjacent pairs and triples.
// Maximize the number of covered occurrences in each row independently.
type disjointReach struct {
	prev, before    int
	best, lag, lag2 int
}

// PickRowShare4 replaces two of the four searches in PickPrunedShare4.
// Both have the direct plan and use the total working footprint as
// secondary key. No right operand or timing changes the choice.
func PickRowShare4(src []int8, m, k int) *Share4 {
	s := newPricedColumns(src, m, k)
	if s == nil {
		return nil
	}
	est := s.estimator()
	best := s.unshared()
	offer := func(q supportQuote) {
		if q.sets <= 65536 && (q.steps < best.steps || q.steps == best.steps && q.bytes < best.bytes) {
			best = q
		}
	}
	offer(est.estimate(shareAccess()))
	offer(est.estimate(shareInstructions()))
	for _, rule := range []RowRule{RowPair, RowDisjoint} {
		points, _ := s.rowPrices(rule)
		ends, score := s.rowPlan(points)
		offer(est.tally(ends, score, sharePrice{}, points))
	}
	return s.emit(best)
}

// pair returns zero for an ineligible gap. Positive triple IDs pack
// (span,final gap) into 1..32385 without a hash table.
func (r *disjointReach) keys(j int) (int, int) {
	gap, span := j-r.prev, j-r.before
	if r.prev == 0 || gap >= 256 {
		return 0, 0
	}
	if r.before == 0 || span >= 256 {
		return gap, 0
	}
	return gap, (span-1)*(span-2)/2 + gap
}

func shareDisjoint(ptr, ids []int, groups int) []disjointReach {
	rows := make([]disjointReach, groups)
	var pairs [256]uint8
	span := min(255, len(ptr)-2)
	triples := make([]uint8, 1+span*(span-1)/2)
	for j := 1; j < len(ptr); j++ {
		col := ids[ptr[j-1]:ptr[j]]
		// Only clear the keys of the new column. Zero is a sentinel.
		for _, g := range col {
			a, b := rows[g].keys(j)
			pairs[a], triples[b] = 0, 0
		}
		for _, g := range col {
			a, b := rows[g].keys(j)
			if pairs[a] < 2 {
				pairs[a]++
			}
			if triples[b] < 2 {
				triples[b]++
			}
		}
		for _, g := range col {
			r := &rows[g]
			a, b := r.keys(j)
			best := r.best
			if a != 0 && pairs[a] == 2 {
				best = max(best, r.lag+2)
			}
			if b != 0 && triples[b] == 2 {
				best = max(best, r.lag2+3)
			}
			r.before, r.prev = r.prev, j
			r.lag2, r.lag, r.best = r.lag, r.best, best
		}
	}
	return rows
}

// Identify identical complete supports with one class slot per group.
// Only membership matters here. Before the 65536th column reset the
// auxiliary 16-bit epoch and lengths, preserving class equivalence.
func duplicatePrices(ptr, ids []int, out []uint16) {
	w := cutWindow{owner: make([]int, len(out)), nodes: make([]cutClass, len(out)+1)}
	for j := 1; j < len(ptr); j++ {
		stamp := uint16(j)
		if stamp == 0 {
			for i := 1; i <= w.used; i++ {
				w.nodes[i].stamp = 0
				w.nodes[i].positions = 1
			}
			stamp = 1
		}
		w.extend(ids[ptr[j-1]:ptr[j]], stamp)
	}
	for g, id := range w.owner {
		if id != 0 && w.nodes[id].members >= 2 {
			out[g] = 368
		}
	}
}

// Slope through the residual at zero sharing and at the most covered
// end. Price is already in sixteenths and includes the linear term 73.
// Round halves up. D(n)-D(n-c) pays for >=2 items, more than 4 steps.
func directChord(n, c int) uint16 {
	if c < 2 {
		return 73
	}
	num := 73*c + directRemainder(n) - 64 - directRemainder(n-c)
	if num < 0 || num > 368*c {
		panic("blockdot: direct slope out of range")
	}
	return uint16((2*num + c) / (2 * c))
}

type RowRule uint8

const (
	RowDuplicate RowRule = iota // same complete support elsewhere
	RowCovered                  // every position has a possible partner
	RowPair                     // replace the singleton charge on two-position rows
	RowChord                    // line through endpoints of the pair-union relaxation
	RowDisjoint                 // endpoints using disjoint pairs and triples
)

func (s *pricedColumns) rowPrices(rule RowRule) ([]uint16, int64) {
	points := make([]uint16, len(s.hdr))
	var matches []disjointReach
	if rule == RowDuplicate {
		duplicatePrices(s.ptr, s.ids, points)
	}
	if rule == RowDisjoint {
		matches = shareDisjoint(s.ptr, s.ids, len(points))
	}
	var correction int64
	for g, r := range s.sizes {
		switch rule {
		case RowCovered, RowPair:
			points[g] = 73
			if r.count == r.covered {
				points[g] = 368
				if rule == RowPair && r.count == 2 {
					points[g] = directChord(2, 2)
				}
			}
		case RowDisjoint:
			r.covered = matches[g].best
			points[g] = directChord(r.count, r.covered)
		case RowChord:
			points[g] = directChord(r.count, r.covered)
		}
		v, _ := r.relax(int(points[g]) - 73)
		correction += int64(v)
	}
	return points, correction
}

func (s *pricedColumns) rowPlan(points []uint16) ([]int, int64) {
	w := newClassSweep(len(s.hdr), points)
	var best [257]cutPrefix
	width := make([]uint8, s.k)
	for j := 1; j <= s.k; j++ {
		chosen := cutPrefix{}
		w.sweep(s.ptr, s.ids, j, 256, func(i int) {
			prev := best[i%257]
			value, pieces := prev.cost+w.cost, prev.pieces+1
			// Starts decrease. Overwrite on equal charges and equal
			// counts to keep the longest last interval.
			if chosen.pieces == 0 || value < chosen.cost || value == chosen.cost && pieces <= chosen.pieces {
				chosen = cutPrefix{cost: value, pieces: pieces}
				width[j-1] = uint8(j - i - 1)
			}
		})
		best[j%257] = chosen
	}
	winner := best[s.k%257]
	ends := make([]int, winner.pieces)
	for j, i := s.k, len(ends)-1; i >= 0; i-- {
		ends[i] = j
		j -= 1 + int(width[j-1])
	}
	return ends, winner.cost
}

func rowChooser(points []uint16) shareDecisions {
	// Each terminal uses one of its members as a temporary sum slot.
	sums := make([]int64, len(points))
	return func(_ int, pool []cutNode, path, active []int) {
		for _, g := range active {
			pool[path[g]].child = g
			sums[g] = 0
		}
		for _, g := range active {
			sums[pool[path[g]].child] += int64(points[g])
		}
		for _, g := range active {
			x := &pool[path[g]]
			if x.child == g && classAmount(-x.slot, x.terms, sums[g]) == int64(x.terms)*sums[g] {
				x.slot = 0
			}
		}
	}
}

// RowQuote records the proxy in sixteenths, the lower bound and the
// actual data-dependent instruction count, excluding the same caller.
type RowQuote struct {
	Plan                *Share4
	Score, Lower, Steps int64
}

func (s *pricedColumns) rowQuote(rule RowRule) *RowQuote {
	points, correction := s.rowPrices(rule)
	ends, score := s.rowPlan(points)
	lower := min(s.direct, 16*int64(s.slots)+((score+64+correction+15)>>4))
	for g, r := range s.sizes {
		s.groups[g] = shareGroup{items: r.count}
	}
	p := &Share4{table: Cut4{m: s.m, k: s.k}}
	if !p.encodeSelected(s.ptr, s.ids, ends, s.hdr, s.groups, sharePrice{}, rowChooser(points)) {
		return nil
	}
	steps := p.StepsA32()
	if lower > steps {
		panic("blockdot: row price bound")
	}
	return &RowQuote{p, score, lower, steps}
}

// TryRowShare4 uses only the left operand, never the measured time.
func TryRowShare4(src []int8, m, k int, rule RowRule) *RowQuote {
	if rule > RowDisjoint {
		return nil
	}
	s := newPricedColumns(src, m, k)
	if s == nil {
		return nil
	}
	return s.rowQuote(rule)
}
