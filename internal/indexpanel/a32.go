//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && anchorprobe && votesprobe && frequentprobe && a32probe)

package indexpanel

import "fmatrix/internal/coindex"

// A32Rule fixes the candidate representatives and their assignment
// before comparing partitions by their A32 instruction counts.
type A32Rule uint8

const (
	A32Clean   A32Rule = iota // intervals with at most 256 distinct masks
	A32Hamming                // frequency order and nearest Hamming (as in PackHot)
	A32Signed                 // same representatives, minimum 13 adds + 17 subs
)

// A single subtraction still beats two additions. Once all one-bit
// candidates are ruled out, two additions are the next possible floor.
func (s *hotBook) signedClosest(x peelMask, ids []byte) uint16 {
	floor := 13
	if len(ids) <= 32 {
		best := uint16(512)
		for _, j := range ids {
			bit := uint32(1) << (j & 31)
			x[j>>5] ^= bit
			u := s.slots[s.slot(x)]
			x[j>>5] ^= bit
			if u == 0 || s.rank[u-1] >= 256 {
				continue
			}
			rank := s.rank[u-1]
			if x[j>>5]&bit == 0 {
				rank += 256
			}
			best = min(best, rank)
		}
		if best < 512 {
			return s.order[best&255]
		}
		floor = 26
	}
	best := 17*128 + 1
	var which uint16
	for _, v := range s.order[:256] {
		other := s.words[v]
		change := anchorXor(x, other)
		lower := 13 * change.width()
		if lower >= best {
			continue
		}
		cost := lower + 4*anchorAnd(change, other).width()
		if cost < best {
			best, which = cost, v
			if best == floor {
				break
			}
		}
	}
	return which
}

// Return both the decision cost and the number of events actually
// emitted. Equal instruction counts need not have equal event counts.
func (s *hotBook) chargeA32(rows []peelMask, ids []byte, q int, rule A32Rule) (int, int) {
	if !s.load(rows, ids, q) {
		return -1, 0
	}
	events, negative := 0, 0
	for _, u := range s.order[256:q] {
		x := s.words[u]
		var v uint16
		if rule == A32Signed {
			v = s.signedClosest(x, ids)
		} else {
			v = s.closest(x, ids)
		}
		s.nearest[u] = v
		y := s.words[v]
		change := anchorXor(x, y)
		f := int(s.count[u])
		events += f * change.width()
		negative += f * anchorAnd(change, y).width()
	}
	return 13*events + 4*negative, events
}

type a32Size struct {
	lo, hi byte
	events uint32
}

func (s *hotBook) patchA32(rows []peelMask, packed, ids []byte, rule A32Rule, plan *coindex.A32Plan, sizes []a32Size) ([]uint32, bool) {
	// Join the evaluated edge log with at most 16 disjoint intervals.
	// Events are allocated exactly once. The log is setup-only.
	total, expected := 0, 0
	var stop [128]byte
	for i, p := range plan.Parts[:plan.Count] {
		if plan.Repair[i] > 0 {
			stop[p.Start] = byte(p.End)
			expected++
		}
	}
	for _, r := range sizes {
		if stop[r.lo] == r.hi {
			total += int(r.events)
			expected--
		}
	}
	if expected != 0 {
		return nil, false
	}
	if total == 0 {
		return nil, true
	}
	fix := make([]uint32, total+1)
	pos, neg := 1, len(fix)
	for i, p := range plan.Parts[:plan.Count] {
		if plan.Repair[i] == 0 {
			continue
		}
		cost, events := s.chargeA32(rows, ids[p.Start:p.End], plan.Support[i], rule)
		if cost != plan.Repair[i] || events > neg-pos {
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

// PackA32 keeps the ordinary immutable VotePlan representation. See
// coindex.PlanA32 for the refinement budget and exactness guarantee.
func PackA32(a []int8, m, k, budget int, rule A32Rule) (*VotePlan, coindex.A32Plan, error) {
	if m > 16384 || budget < 0 || rule > A32Signed {
		return nil, coindex.A32Plan{}, ErrShape
	}
	rows, packed, ids, err := hotInput(a, m, k)
	if err != nil {
		return nil, coindex.A32Plan{}, err
	}
	var book hotBook
	var local [16]a32Size
	log := local[:0]
	var charge func(coindex.Interval) int
	if rule != A32Clean {
		charge = func(p coindex.Interval) int {
			if book.id == nil {
				book.id = make([]uint16, m)
			}
			value, n := book.chargeA32(rows, ids[p.Start:p.End], p.Q, rule)
			if value > 0 {
				log = append(log, a32Size{byte(p.Start), byte(p.End), uint32(n)})
			}
			return value
		}
	}
	plan, ok := coindex.PlanA32(packed, m, ids, budget, charge)
	if !ok {
		return nil, coindex.A32Plan{}, ErrShape
	}
	fix, ok := book.patchA32(rows, packed, ids, rule, &plan, log)
	if !ok {
		return nil, coindex.A32Plan{}, ErrShape
	}
	base, err := emitSuffixes(packed, m, k, ids, plan.SuffixPlan)
	if err != nil {
		return nil, coindex.A32Plan{}, err
	}
	return &VotePlan{base, fix}, plan, nil
}
