//go:build armprobe || chainbench

package blockdot

// The class representation and slot lifetimes are the same as cutWindow.
// Here an empty class costs zero. Inserting or removing a member changes
// the discount from writing every raw position separately.
type shareWindow cutWindow

func (w *shareWindow) create(positions uint16) int {
	id := w.free
	if id != 0 {
		w.free = w.nodes[id].link
	} else {
		w.used++
		id = w.used
	}
	w.nodes[id] = cutClass{positions: positions}
	return id
}

// S(f,t)-S(f-1,t), where S(f,t) = max(0,(f-1)*(t-1)-6).
// f*t counts actual entries of a class, so it fits in int.
func shareMarginal(f int, t uint16) int {
	return shareStorage().marginal(f, int(t))
}

// A direct occurrence costs point, a lookup costs reference, and
// opening(t) is the cost of materializing a support of t positions.
// The ARM count uses sixteenths of an instruction. The other costs
// are in halfwords, or a weighted sum of them.
type sharePrice struct {
	point, reference, fixed, minimum int
	arm, guard                       bool
}

func shareStorage() sharePrice { return sharePrice{point: 1, reference: 1, fixed: 5, minimum: 15} }
func shareAccess() sharePrice  { return sharePrice{point: 3, reference: 5, fixed: 5, minimum: 12} }
func shareBalance() sharePrice { return sharePrice{point: 13, reference: 17, fixed: 45, minimum: 12} }
func shareInstructions() sharePrice {
	return sharePrice{point: 73, reference: 144, minimum: 14, arm: true}
}

func (r ShareRule) price() sharePrice {
	switch r {
	case ShareTraffic, ShareOrderedTraffic:
		return shareAccess()
	case ShareBalanced, ShareGuarded:
		p := shareBalance()
		p.guard = r == ShareGuarded
		return p
	case ShareA32:
		return shareInstructions()
	}
	return shareStorage()
}

func (p sharePrice) opening(t int) int {
	if p.arm {
		return 16 * shareBuildA32(t)
	}
	return p.point*t + p.fixed
}

func (p sharePrice) cannotShare(groups, limit int) bool {
	if groups < 2 || limit == 1 {
		return true
	}
	// The alternating odd/even cost of building the table is not affine.
	if p.arm {
		return false
	}
	return groups <= p.opening(limit)/(p.point*limit-p.reference)
}

func (p sharePrice) gain(f, t int) int64 {
	// For 7C+2A, only t=2 with 8..10 users can increase either
	// resource relative to direct. Eleven users tie on traffic.
	if p.guard && t == 2 && f < 11 {
		return 0
	}
	// Raising the direct price must never admit a singleton class.
	if p.arm && p.point != 73 && (f < 2 || t < 2) {
		return 0
	}
	return int64(f)*int64(p.point*t-p.reference) - int64(p.opening(t))
}

func (p sharePrice) marginal(f, t int) int {
	if p.guard && t == 2 && f == 11 {
		// The previous discount was zero. Apply 9*11-71, not
		// the unconstrained per-user increment of nine.
		return int(p.gain(f, t))
	}
	if p.arm && p.point != 73 && f == 2 {
		// The artificial discount for one user was clamped to zero.
		// The second user therefore earns the entire positive discount.
		return int(max(0, p.gain(f, t)))
	}
	return int(max(0, min(int64(p.point*t-p.reference), p.gain(f, t))))
}

func (w *shareWindow) extend(column []int, stamp uint16, price sharePrice) {
	w.cost += int64(len(column)) * int64(price.point)
	first := 0
	for _, row := range column {
		id := w.owner[row]
		if id == 0 {
			// Classes of one position never produce a discount.
			if first == 0 {
				first = w.create(1)
			}
			w.owner[row] = first
			w.nodes[first].members++
			continue
		}
		p := &w.nodes[id]
		if p.stamp != stamp {
			if p.members == 1 {
				// Both the old and new class have zero discount.
				p.positions++
				continue
			}
			p.stamp = stamp
			p.link = w.create(p.positions + 1)
		}
		w.owner[row] = p.link
		child := &w.nodes[p.link]
		child.members++
		w.cost += int64(price.marginal(p.members, int(p.positions)) - price.marginal(child.members, int(child.positions)))
		p.members--
		if p.members == 0 {
			p.link, w.free = w.free, id
		}
	}
}

// shareSearch minimizes sum min(f*t,f+t+5) under the same CSC contract
// and tie rule as cutSearch. Only a strict saving warrants a shared set.
// The fixed header per virtual row is independent of the partition.
func shareSearch(ptr, ids []int, groups, limit int) (ends []int, cost int64) {
	return sharePlan(ptr, ids, groups, limit, shareStorage())
}

func sharePlan(ptr, ids []int, groups, limit int, price sharePrice) (ends []int, cost int64) {
	k := len(ptr) - 1
	if k == 0 {
		return nil, 0
	}
	limit = min(limit, k)
	peak := 0
	for i := range k {
		peak = max(peak, ptr[min(k, i+limit)]-ptr[i])
	}
	// Even a maximal set cannot pay for itself if there are too
	// few groups. Divide the threshold only once to avoid overflow.
	if peak < price.minimum || price.cannotShare(groups, limit) {
		ends = make([]int, (k+limit-1)/limit)
		for i := range ends {
			ends[i] = k - (len(ends)-1-i)*limit
		}
		return ends, int64(len(ids)) * int64(price.point)
	}
	peak = min(peak, groups)
	if limit < 31 {
		peak = min(peak, (1<<limit)-1)
	}
	owner := make([]int, groups)
	nodes := make([]cutClass, peak+1)
	var best [256]cutPrefix
	width := make([]uint8, k)
	for i := range k {
		stop := min(k, i+limit)
		touched := ids[ptr[i]:ptr[stop]]
		w := shareWindow{owner: owner, nodes: nodes}
		base := best[uint8(i)]
		best[uint8(i)] = cutPrefix{}
		pieces := base.pieces + 1
		for j := i; j < stop; j++ {
			if len(touched) < price.minimum {
				w.cost = int64(ptr[j+1]-ptr[i]) * int64(price.point)
			} else {
				w.extend(ids[ptr[j]:ptr[j+1]], uint16(j-i+1), price)
			}
			candidate := base.cost + w.cost
			p := &best[uint8(j+1)]
			if p.pieces == 0 || candidate < p.cost || candidate == p.cost && pieces < p.pieces {
				*p = cutPrefix{candidate, pieces}
				width[j] = uint8(j - i)
			}
		}
		if len(touched) < price.minimum {
			continue
		}
		if len(touched) >= groups {
			clear(owner)
		} else {
			for _, row := range touched {
				owner[row] = 0
			}
		}
	}
	winner := best[uint8(k)]
	ends = make([]int, winner.pieces)
	for n, j := len(ends), k; n > 0; n-- {
		ends[n-1] = j
		j -= 1 + int(width[j-1])
	}
	return ends, winner.cost
}
