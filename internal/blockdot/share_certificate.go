//go:build armprobe || chainbench

package blockdot

// An occurrence can participate in a shared support exactly when
// one of its incident consecutive pairs also occurs consecutively in
// another group, within a single legal window. A negative last index
// means the previous occurrence was already covered by its left pair.
type supportReach struct {
	count, covered, last int
}

func shareCoverage(ptr, ids []int, groups, limit int) []supportReach {
	rows := make([]supportReach, groups)
	var stamp, freq [256]int
	for j := 1; j < len(ptr); j++ {
		col := ids[ptr[j-1]:ptr[j]]
		for _, id := range col {
			prev := rows[id].last
			gap := j - max(prev, -prev)
			if prev != 0 && gap < limit {
				if stamp[gap] != j {
					stamp[gap] = j
					freq[gap] = 0
				}
				freq[gap]++
			}
		}
		for _, id := range col {
			p := &rows[id]
			p.count++
			old := p.last
			gap := j - max(old, -old)
			p.last = j
			if old != 0 && gap < limit && freq[gap] >= 2 {
				if old > 0 {
					p.covered++
				}
				p.covered++
				p.last = -j
			}
		}
	}
	return rows
}

// Residual after the 73/16 direct price, in sixteenths. The encoder
// exhausts 4094 positions per header before opening another one.
func directRemainder(u int) int {
	full, r := u/4094, u%4094
	cost := 66 * full
	if r != 0 {
		cost += 16 + ((-r) & 255) + 24*(r%4)
	}
	return cost
}

func (s supportReach) relax(a int) (int, int) {
	v := directRemainder(s.count) - a*s.count
	best := s.count
	for u := s.count - s.covered; u <= s.count-2; u++ {
		if q := 64 + directRemainder(u) - a*u; q < v {
			v, best = q, u
		}
	}
	return v, best
}

type pricedColumns struct {
	m, k     int
	ptr, ids []int
	hdr      []uint32
	sizes    []supportReach
	groups   []shareGroup
	slots    int
	direct   int64
}

func newPricedColumns(src []int8, m, k int) *pricedColumns {
	if !cutShape(src, m, k) {
		return nil
	}
	ptr, ids, hdr := cutColumns(src, m, k)
	s := &pricedColumns{m: m, k: k, ptr: ptr, ids: ids, hdr: hdr}
	s.sizes = shareCoverage(ptr, ids, len(hdr), 256)
	s.groups = make([]shareGroup, len(hdr))
	for _, row := range s.sizes {
		s.slots += max(1, (row.count+4093)/4094)
		s.direct += int64(73*row.count+directRemainder(row.count)) / 16
	}
	s.direct += 16 * int64(s.slots)
	return s
}

func adjustedPrice(a int) sharePrice {
	p := shareInstructions()
	if a != 0 {
		p.minimum = 4
		p.point += a
	}
	return p
}

// Dual4 keeps an executable Share4 plan and a lower bound for the
// fixed-order legal family. Equal bounds certify the guest count.
// Complete concerns the integer lower-bound search, not optimality
// of the returned product or its time on a physical processor.
type Dual4 struct {
	Plan                               *Share4
	Steps, Lower, BaseLower, BaseSteps int64
	Rule                               ShareRule
	Adjustment, LowerAt, Queries       int
	Complete                           bool
}

// A candidate only needs group counts. Delay allocating the actual
// dictionary, references, headers and positions until the winner is known.
type supportQuote struct {
	ends               []int
	cost, steps, bytes int64
	direct, sets       int
	price              sharePrice
	points             []uint16
}

type shareEstimator struct {
	*pricedColumns
	owner []int
	nodes []cutClass
}

func (s *pricedColumns) estimator() *shareEstimator {
	return &shareEstimator{s, make([]int, len(s.hdr)), make([]cutClass, len(s.hdr)+1)}
}

func (s *pricedColumns) unshared() supportQuote {
	return supportQuote{steps: s.direct, bytes: 4*int64(s.slots) + 2*int64(len(s.ids)), direct: len(s.ids)}
}

// class.members is negated once the build charge has been paid. A class
// covers every group with the same support in the current interval.
func (s *shareEstimator) estimate(price sharePrice) supportQuote {
	ends, cost := sharePruned(s.ptr, s.ids, len(s.hdr), 256, price)
	if cost == int64(len(s.ids))*int64(price.point) {
		q := s.unshared()
		q.cost = cost
		return q
	}
	return s.tally(ends, cost, price, nil)
}

func (s *shareEstimator) tally(ends []int, cost int64, price sharePrice, points []uint16) supportQuote {
	clear(s.groups)
	var sum []int64
	if points != nil {
		sum = make([]int64, len(s.nodes))
	}
	q := supportQuote{ends: ends, cost: cost, price: price, points: points,
		steps: 16 * int64(s.slots), bytes: 4 * int64(s.slots)}
	start := 0
	for _, end := range ends {
		w := cutWindow{owner: s.owner, nodes: s.nodes}
		for j := start; j < end; j++ {
			w.extend(s.ids[s.ptr[j]:s.ptr[j+1]], uint16(j-start+1))
		}
		active := s.ids[s.ptr[start]:s.ptr[end]]
		if points != nil {
			clear(sum[:w.used+1])
			for _, g := range active {
				if s.groups[g].items != end {
					s.groups[g].items = end
					sum[w.owner[g]] += int64(points[g])
				}
			}
		}
		for _, g := range active {
			id := w.owner[g]
			if id == 0 {
				continue
			}
			w.owner[g] = 0
			row, class := &s.groups[g], &w.nodes[id]
			n, m := int(class.positions), class.members
			if m > 0 {
				direct := false
				if points != nil {
					direct = classAmount(m, n, sum[id]) == int64(n)*sum[id]
				} else {
					direct = price.gain(m, n) <= 0
				}
				if direct {
					row.direct += n
					continue
				}
				q.sets++
				q.steps += int64(shareBuildA32(n))
				q.bytes += 2 * int64(n+5)
				class.members = -m
			}
			row.refs++
		}
		start = end
	}
	if q.sets > 0 {
		q.steps += 4
	}
	for _, row := range s.groups {
		r, u := row.refs, row.direct
		q.direct += u
		q.steps += int64(9*r + 4*((r+2046)/2047) + (73*u+directRemainder(u))/16)
		q.bytes += 2 * int64(u+r)
	}
	return q
}

func (s *pricedColumns) emit(q supportQuote) *Share4 {
	for i, row := range s.sizes {
		s.groups[i] = shareGroup{items: row.count}
	}
	p := &Share4{table: Cut4{m: s.m, k: s.k}}
	if q.sets == 0 {
		p.encodeDirect(s.ptr, s.ids, s.hdr, s.groups)
	} else if q.points != nil {
		if !p.encodeSelected(s.ptr, s.ids, q.ends, s.hdr, s.groups, q.price, rowChooser(q.points)) {
			return nil
		}
	} else if !p.encode(s.ptr, s.ids, q.ends, s.hdr, s.groups, q.price) {
		return nil
	}
	if p.StepsA32() != q.steps || int64(p.Bytes())+4*int64(p.WorkLen4()) != q.bytes ||
		len(p.direct) != q.direct || len(p.table.size) != q.sets {
		panic("blockdot: selected schedule changed")
	}
	return p
}

func (s *shareEstimator) eval(a int) (supportQuote, int64, int) {
	q := s.estimate(adjustedPrice(a))
	cost, slope := q.cost, q.direct
	for _, r := range s.sizes {
		correction, u := r.relax(a)
		cost += int64(correction)
		slope -= u
	}
	lower := min(s.direct, 16*int64(s.slots)+((cost+64+15)>>4))
	return q, lower, slope
}

// CertifyShare4 retains the five candidates of PickShare4. It searches
// at most eight further prices to maximize the integer lower bound on
// [0,128]. The slope is available even for an oversized dictionary.
// Candidates with more than 65536 sets cannot become the winner.
func CertifyShare4(src []int8, m, k int) *Dual4 {
	return selectShare4(src, m, k, true)
}

// PickPrunedShare4 leaves PickShare4's menu and tie order unchanged.
func PickPrunedShare4(src []int8, m, k int) (*Share4, ShareRule) {
	if d := selectShare4(src, m, k, false); d != nil {
		return d.Plan, d.Rule
	}
	return nil, ShareDirect
}

func selectShare4(src []int8, m, k int, full bool) *Dual4 {
	cols := newPricedColumns(src, m, k)
	if cols == nil {
		return nil
	}
	s := cols.estimator()
	best := s.unshared()
	opt := &Dual4{Complete: full, Steps: best.steps, Rule: ShareDirect}
	offer := func(q supportQuote, rule ShareRule, a int) {
		if q.sets <= 65536 && (q.steps < best.steps || q.steps == best.steps && q.bytes < best.bytes) {
			best, opt.Steps, opt.Rule, opt.Adjustment = q, q.steps, rule, a
		}
	}
	for _, rule := range []ShareRule{Share256, ShareTraffic, ShareBalanced} {
		offer(s.estimate(rule.price()), rule, 0)
	}
	p, lo, _ := s.eval(0)
	offer(p, ShareA32, 0)
	opt.Lower, opt.BaseLower, opt.BaseSteps, opt.Queries = lo, lo, opt.Steps, 1
	left, right := 1, 128
	for full && left <= right && opt.Lower < opt.Steps {
		a := (left + right) / 2
		q, l, slope := s.eval(a)
		opt.Queries++
		offer(q, ShareA32, a)
		if l > opt.Lower {
			opt.Lower, opt.LowerAt = l, a
		}
		if slope == 0 {
			break
		}
		if slope > 0 {
			left = a + 1
		} else {
			right = a - 1
		}
	}
	if opt.Lower > opt.Steps {
		panic("blockdot: invalid dual bound")
	}
	opt.Plan = s.emit(best)
	if opt.Plan == nil {
		return nil
	}
	return opt
}
