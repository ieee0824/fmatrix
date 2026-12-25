//go:build armprobe || chainbench

package blockdot

// Equal nonempty supports in the current interval share a class. During
// a column update link points to its unique child. For an empty class
// the same field links reusable slots. All slot numbers start at one.
type cutClass struct {
	members, link    int
	positions, stamp uint16
}

type cutWindow struct {
	owner      []int
	nodes      []cutClass
	used, free int
	cost       int64
}

func (w *cutWindow) create(positions uint16) int {
	id := w.free
	if id != 0 {
		w.free = w.nodes[id].link
	} else {
		w.used++
		id = w.used
	}
	w.nodes[id] = cutClass{positions: positions}
	w.cost += 5 + int64(positions)
	return id
}

// Append one column, touching only its incident virtual rows. The same
// row never appears twice in a column, so a child is not a parent again
// until the next column. There is no dependence on the order of rows.
func (w *cutWindow) extend(column []int, stamp uint16) {
	first := 0
	for _, row := range column {
		id := w.owner[row]
		if id == 0 {
			w.cost++ // one more nonempty virtual row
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
				// The sole member moves with its class.
				p.positions++
				w.cost++
				continue
			}
			p.stamp = stamp
			p.link = w.create(p.positions + 1)
		}
		child := p.link
		w.owner[row] = child
		w.nodes[child].members++
		p.members--
		if p.members == 0 {
			// No unprocessed member can still refer to this slot.
			w.cost -= 5 + int64(p.positions)
			p.link, w.free = w.free, id
		}
	}
}

type cutPrefix struct {
	cost   int64
	pieces int
}

// cutSearch minimizes sum(R+5D+T) over consecutive blocks of width
// 1..limit. Each column lists distinct virtual rows in any order. The
// caller validates the CSC arrays, 0-based row IDs and 1 <= limit <= 256.
// Ends are exclusive. See docs/CUT_SEARCH.md for the tie rule and proof.
func cutSearch(ptr, ids []int, groups, limit int) (ends []int, cost int64) {
	k := len(ptr) - 1
	if k == 0 {
		return nil, 0
	}
	limit = min(limit, k)
	if len(ids) == 0 || limit == 1 {
		// Empty columns alone give no preference beyond the tie rule.
		// With width one each nonempty column has exactly one singleton.
		ends = make([]int, (k+limit-1)/limit)
		for i := range ends {
			ends[i] = k - (len(ends)-1-i)*limit
			if limit == 1 && ptr[i] != ptr[i+1] {
				cost += int64(ptr[i+1]-ptr[i]) + 6
			}
		}
		return ends, cost
	}

	// Even during a split, every live class has a distinct nonempty
	// support and at least one member. No growth is needed in extend.
	peak := 0
	for i := range k {
		peak = max(peak, ptr[min(k, i+limit)]-ptr[i])
	}
	peak = min(peak, groups)
	if limit < 31 {
		peak = min(peak, (1<<limit)-1)
	}
	owner := make([]int, groups)
	nodes := make([]cutClass, peak+1)
	// Only endpoints in (i,i+limit] are live after retiring prefix i.
	// Their low eight bits are distinct. Store length minus one to
	// reconstruct cuts of any width from one to 256 with one byte.
	var best [256]cutPrefix
	width := make([]uint8, k)
	for i := range k {
		w := cutWindow{owner: owner, nodes: nodes}
		stop := min(k, i+limit)
		base := best[uint8(i)]
		best[uint8(i)] = cutPrefix{}
		pieces := base.pieces + 1
		for j := i; j < stop; j++ {
			w.extend(ids[ptr[j]:ptr[j+1]], uint16(j-i+1))
			candidate := base.cost + w.cost
			p := &best[uint8(j+1)]
			// Starts are increasing. Keeping the first exact tie
			// prefers a longer last block, then the prefix's winner.
			if p.pieces == 0 || candidate < p.cost || candidate == p.cost && pieces < p.pieces {
				*p = cutPrefix{candidate, pieces}
				width[j] = uint8(j - i)
			}
		}
		// Do not pay O(groups) for each start in a sparse input.
		touched := ids[ptr[i]:ptr[stop]]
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
