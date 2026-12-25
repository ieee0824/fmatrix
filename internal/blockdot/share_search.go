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

type sharePrice struct {
	point, reference, minimum int
}

// Costs in pairs of bytes. A stored or fetched table entry needs
// one count and four halfwords in both models.
func shareStorage() sharePrice { return sharePrice{1, 1, 15} }
func shareAccess() sharePrice  { return sharePrice{3, 5, 12} }

func (p sharePrice) gain(f, t int) int {
	return f*(p.point*t-p.reference) - p.point*t - 5
}

func (p sharePrice) marginal(f, t int) int {
	return max(0, min(p.point*t-p.reference, p.gain(f, t)))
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
	if peak < price.minimum || limit == 1 || groups <= (price.point*limit+5)/(price.point*limit-price.reference) {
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
