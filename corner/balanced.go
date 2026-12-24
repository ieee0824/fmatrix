package corner

// backwardScore takes a parent i and its first child j. It returns
// whether i is optional, and for a mandatory center the length of
// the optional run immediately preceding it. The final center of a
// component is always mandatory. Different walks are disjoint.
func backwardScore(a, b []linkedInterval, i, j int, tie bool) (optional bool, steps int) {
	nextA, nextB := a[i].next, b[j].next
	if (nextB < 0 || !a[i].containsStart(b[nextB].from, tie)) &&
		nextA >= 0 && a[nextA].from < b[j].to {
		return true, 0
	}
	for {
		parent := b[j].prev
		if parent < 0 || b[parent].to <= a[i].from {
			return false, steps
		}
		// i is the last child of parent. If its predecessor was also
		// a child, this parent is mandatory and belongs to another walk.
		prev := a[i].prev
		if prev >= 0 && b[parent].containsStart(a[prev].from, !tie) {
			return false, steps
		}
		steps++
		a, b, i, j, tie = b, a, parent, i, !tie
	}
}

// Number stars by the birth of their first child. At y[j]'s opening
// there are hi-lo active x intervals. Of these, only those that opened
// after this owner's preceding query can be new parents. The indexed
// tree selects them in x opening order without listing all the pairs.
func selectFirst(x []level, ends []int, y []level, ties bool, last []int, tree latestTree, tickets *ticketStream, offset uint64, visit func(int, int)) {
	clear(last)
	clear(tree)
	lo, hi := 0, 0
	for j := range y {
		if tickets.done == tickets.count {
			break
		}
		t := y[j].from
		for hi < len(x) && (x[hi].from < t || ties && x[hi].from == t) {
			hi++
			tree.add(hi, 1)
		}
		for lo < len(ends) && x[ends[lo]].to <= t {
			tree.add(ends[lo]+1, -1)
			lo++
		}
		prev := last[y[j].owner]
		last[y[j].owner] = hi
		if hi == prev || hi == lo {
			continue
		}
		before := tree.before(prev)
		end := offset + uint64(hi-lo-before)
		for tickets.done < tickets.count && tickets.current < end {
			i := tree.index(before + int(tickets.current-offset) + 1)
			visit(i, j)
			tickets.done++
			tickets.advance()
		}
		offset = end
	}
}

func (s *RankSample) recordBack(optional bool, steps int) {
	s.Draws++
	if optional {
		s.Optional++
	}
	s.OddFollowers += steps & 1
	s.Steps = addCount(s.Steps, steps)
}

// BalancedRank uses the same sampling budget and integer strata as
// StratifiedRank. Each score lies in [1/2,1]. Optional centers and
// followers of odd runs are disjoint; each costs half a unit. A
// different enumeration can change the variance within a stratum.
// This is a rank diagnostic and does not approximate any matrix entry.
func BalancedRank(a, b *Matrix, budget int, draw func(uint64) uint64) (RankSample, error) {
	return sampleRank(a, b, budget, draw, balancedDesign)
}
