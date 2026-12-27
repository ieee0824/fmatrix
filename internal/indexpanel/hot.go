//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && anchorprobe && votesprobe && frequentprobe)

package indexpanel

import (
	"math/bits"
	"slices"

	"fmatrix/internal/coindex"
)

// hotBook is reused on each interval. Identifiers in id refer to the
// insertion order. rank instead orders the same keys by decreasing
// frequency then increasing binary value, independent of row order.
type hotBook struct {
	slots                       [2048]uint16
	words                       [coindex.HotSupport]peelMask
	count, order, rank, nearest [coindex.HotSupport]uint16
	id                          []uint16
}

func (s *hotBook) slot(x peelMask) uint32 {
	v := x[0]*0x9e3779b1 ^ x[1]*0x85ebca6b ^ x[2]*0xc2b2ae35 ^ x[3]*0x27d4eb2f
	h := (v ^ (v >> 16)) * 0x9e3779b1 >> 21
	for s.slots[h] != 0 && s.words[s.slots[h]-1] != x {
		h = (h + 1) & 2047
	}
	return h
}

func (s *hotBook) less(i, j uint16) int {
	if a, b := s.count[i], s.count[j]; a != b {
		return int(b) - int(a)
	}
	for h := 3; h >= 0; h-- {
		a, b := s.words[i][h], s.words[j][h]
		if a < b {
			return -1
		}
		if a > b {
			return 1
		}
	}
	return 0
}

func (s *hotBook) closest(x peelMask, ids []byte) uint16 {
	// All observed masks are already in the hash table. Testing each
	// one-bit neighbour may settle the answer without 256 popcounts.
	// For wide intervals prefer the bounded linear scan.
	best := uint16(256)
	if len(ids) <= 32 {
		for _, j := range ids {
			x[j>>5] ^= 1 << (j & 31)
			u := s.slots[s.slot(x)]
			x[j>>5] ^= 1 << (j & 31)
			if u != 0 {
				best = min(best, s.rank[u-1])
			}
		}
		if best < 256 {
			return s.order[best]
		}
	}
	minDist := 129
	var which uint16
	for _, v := range s.order[:256] {
		d := anchorXor(x, s.words[v]).width()
		if d < minDist {
			which, minDist = v, d
			if d == 1 || d == 2 && len(ids) <= 32 {
				break
			}
		}
	}
	return which
}

func (s *hotBook) load(rows []peelMask, ids []byte, q int) bool {
	if q <= 256 || q > coindex.HotSupport || len(s.id) != len(rows) {
		return false
	}
	var mask peelMask
	for _, j := range ids {
		mask.set(int(j))
	}
	clear(s.slots[:])
	n := 0
	for row, x := range rows {
		v := anchorAnd(x, mask)
		h := s.slot(v)
		if s.slots[h] == 0 {
			if n >= q {
				return false
			}
			s.words[n], s.order[n], s.count[n] = v, uint16(n), 0
			n++
			s.slots[h] = uint16(n)
		}
		u := s.slots[h] - 1
		s.id[row] = u
		s.count[u]++
	}
	if n != q {
		return false
	}
	slices.SortFunc(s.order[:q], s.less)
	for j, u := range s.order[:q] {
		s.rank[u] = uint16(j)
		s.nearest[u] = u
	}
	return true
}

func (s *hotBook) evaluate(rows []peelMask, ids []byte, q int) int {
	if !s.load(rows, ids, q) {
		return -1
	}
	cost := 0
	for _, u := range s.order[256:q] {
		other := s.closest(s.words[u], ids)
		s.nearest[u] = other
		cost += int(s.count[u]) * anchorXor(s.words[u], s.words[other]).width()
	}
	return cost
}

func (s *hotBook) writeChanges(packed []byte, fix []uint32, pos, neg int) (int, int, bool) {
	for row, u := range s.id {
		v := s.nearest[u]
		if u == v {
			continue
		}
		for h, w := range anchorXor(s.words[u], s.words[v]) {
			for w != 0 {
				if pos >= neg {
					return pos, neg, false
				}
				j := 32*h + bits.TrailingZeros32(w)
				w &= w - 1
				at := len(s.id)*(j>>3) + row
				bit := byte(1) << (j & 7)
				event := uint32(row)<<8 | uint32(j)
				if packed[at]&bit != 0 {
					fix[pos] = event
					pos++
				} else {
					neg--
					fix[neg] = event
				}
				packed[at] ^= bit
			}
		}
	}
	return pos, neg, true
}

// Rewrite only exceptional bits of the temporary left matrix. This
// lets the ordinary suffix encoder choose its original rank order,
// with no tag branch, overflow address or wider index in the hot loop.
func (s *hotBook) patch(rows []peelMask, packed, ids []byte, plan *coindex.HotPlan) ([]uint32, bool) {
	total := 0
	for _, e := range plan.Errors[:plan.Count] {
		total += e
	}
	if total == 0 {
		return nil, true
	}
	fix := make([]uint32, total+1)
	pos, neg := 1, len(fix)
	for i, p := range plan.Parts[:plan.Count] {
		if plan.Errors[i] == 0 {
			continue
		}
		if s.evaluate(rows, ids[p.Start:p.End], plan.Support[i]) != plan.Errors[i] {
			return nil, false
		}
		var ok bool
		pos, neg, ok = s.writeChanges(packed, fix, pos, neg)
		if !ok {
			return nil, false
		}
	}
	fix[0] = uint32(pos - 1)
	return fix, pos == neg
}

func hotInput(a []int8, m, k int) ([]peelMask, []byte, []byte, error) {
	rows, active, err := peelRows(a, m, k)
	if err != nil {
		return nil, nil, nil, err
	}
	packed := make([]byte, m*(k/8))
	for j := range k / 8 {
		col := packed[j*m:]
		for i, x := range rows {
			col[i] = byte(x[j>>2] >> ((j & 3) * 8))
		}
	}
	var cols [128]byte
	n := 0
	for j := range k {
		if active.bit(j) != 0 {
			cols[n] = byte(j)
			n++
		}
	}
	ids := cols[:max(n, 1)]
	return rows, packed, ids, nil
}

// PackHot retains up to 256 frequent masks per interval and corrects
// all other rows. A positive budget limits refinements. Zero certifies
// the optimum for the interval and frequency rule, not over all codes.
func PackHot(a []int8, m, k, budget int) (*VotePlan, coindex.HotPlan, error) {
	if m > 16384 || budget < 0 {
		return nil, coindex.HotPlan{}, ErrShape
	}
	rows, packed, ids, err := hotInput(a, m, k)
	if err != nil {
		return nil, coindex.HotPlan{}, err
	}
	var book hotBook
	plan, ok := coindex.PlanHot(packed, m, ids, budget, func(p coindex.Interval) int {
		if book.id == nil {
			book.id = make([]uint16, m)
		}
		return book.evaluate(rows, ids[p.Start:p.End], p.Q)
	})
	if !ok {
		return nil, coindex.HotPlan{}, ErrShape
	}
	fix, ok := book.patch(rows, packed, ids, &plan)
	if !ok {
		return nil, coindex.HotPlan{}, ErrShape
	}
	base, err := emitSuffixes(packed, m, k, ids, plan.SuffixPlan)
	if err != nil {
		return nil, coindex.HotPlan{}, err
	}
	return &VotePlan{base, fix}, plan, nil
}
