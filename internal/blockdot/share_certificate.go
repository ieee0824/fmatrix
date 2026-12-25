//go:build chainbench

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

func (s *pricedColumns) pack(price sharePrice) (*Share4, int64) {
	for i, row := range s.sizes {
		s.groups[i] = shareGroup{items: row.count}
	}
	ends, cost := sharePlan(s.ptr, s.ids, len(s.hdr), 256, price)
	p := &Share4{table: Cut4{m: s.m, k: s.k}}
	if !p.encode(s.ptr, s.ids, ends, s.hdr, s.groups, price) {
		return nil, cost
	}
	return p, cost
}

func adjustedPrice(a int) sharePrice {
	p := shareInstructions()
	if a != 0 {
		p.minimum = 4
		p.point += a
	}
	return p
}

// All counts exclude the same caller and prologue. If a relaxed
// optimum overflows the table we can still use its lower bound,
// but it is not a candidate and gives us no encoded slope.
func (s *pricedColumns) evaluation(a int) (*Share4, int64, int) {
	p, cost := s.pack(adjustedPrice(a))
	slope := 0
	for _, r := range s.sizes {
		correction, u := r.relax(a)
		cost += int64(correction)
		slope -= u
	}
	if p != nil {
		slope += len(p.direct)
	}
	lower := min(s.direct, 16*int64(s.slots)+((cost+64+15)>>4))
	return p, lower, slope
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

func (d *Dual4) offer(p *Share4, rule ShareRule, a int) {
	if p == nil {
		return
	}
	steps := p.StepsA32()
	footprint := func(q *Share4) int64 { return int64(q.Bytes()) + 4*int64(q.WorkLen4()) }
	if d.Plan == nil || steps < d.Steps || steps == d.Steps && footprint(p) < footprint(d.Plan) {
		d.Plan, d.Steps, d.Rule, d.Adjustment = p, steps, rule, a
	}
}

// CertifyShare4 includes every member of PickShare4's menu. At most
// eight further adjusted searches are needed to maximize the integer
// lower bound on [0,128]. No right operand or measurements are used.
func CertifyShare4(src []int8, m, k int) *Dual4 {
	s := newPricedColumns(src, m, k)
	if s == nil {
		return nil
	}
	opt := &Dual4{Complete: true}
	opt.offer(TryShare4(src, m, k, ShareDirect), ShareDirect, 0)
	for _, rule := range []ShareRule{Share256, ShareTraffic, ShareBalanced} {
		p, _ := s.pack(rule.price())
		opt.offer(p, rule, 0)
	}
	p, lo, _ := s.evaluation(0)
	opt.offer(p, ShareA32, 0)
	opt.Lower, opt.BaseLower, opt.BaseSteps, opt.Queries = lo, lo, opt.Steps, 1
	left, right := 1, 128
	for left <= right && opt.Lower < opt.Steps {
		a := (left + right) / 2
		q, l, slope := s.evaluation(a)
		opt.Queries++
		opt.offer(q, ShareA32, a)
		if l > opt.Lower {
			opt.Lower, opt.LowerAt = l, a
		}
		if q == nil {
			opt.Complete = opt.Lower == opt.Steps
			break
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
	return opt
}
