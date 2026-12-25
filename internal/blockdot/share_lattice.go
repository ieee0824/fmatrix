//go:build armprobe || chainbench

package blockdot

import (
	"math"
	"slices"
)

// Keep the residues of every change of column and of the two ends.
// Differently ordered lists are conservatively treated as different
// columns. This may add candidates, but never removes a real change.
// offsets[0:n] stores sorted residues; offsets[n] closes the period.
type cutLatticeGrid struct {
	offsets [257]uint16
	n, last int
}

// Prepare a zero-initialized grid. Once a residue has been admitted
// no later change at that same residue can add another candidate.
func (g *cutLatticeGrid) prepare(ptr, ids []int, limit int) {
	k := len(ptr) - 1
	tail := k % limit
	g.n = 1
	if tail != 0 {
		g.offsets[tail] = 1
		g.n++
	}
	r := 0
	for j := 1; j < k && g.n < limit; j++ {
		r++
		if r == limit {
			r = 0
		}
		if r != 0 && g.offsets[r] == 0 && !slices.Equal(ids[ptr[j-1]:ptr[j]], ids[ptr[j]:ptr[j+1]]) {
			g.offsets[r] = 1
			g.n++
		}
	}
	g.finish(k, limit)
}

// The no-growth constraint removes the usual concavity at three
// positions for 8..10 users. Keep both ends of each run and at most
// seven interior coordinates before closing the grid modulo limit.
// See docs/GUARD_LATTICE.md for the two-sided shift and tie proof.
func (g *cutLatticeGrid) prepareGuard(ptr, ids []int, limit int) {
	k := len(ptr) - 1
	if limit <= 4 {
		g.n, g.last = limit, k
		for i := 1; i <= limit; i++ {
			g.offsets[i] = uint16(i)
		}
		return
	}
	g.n = 1
	mark := func(x int) {
		if r := x % limit; r != 0 && g.offsets[r] == 0 {
			g.offsets[r] = 1
			g.n++
		}
	}
	mark(k)
	for a := 0; a < k && g.n < limit; {
		col := ids[ptr[a]:ptr[a+1]]
		b := a + 1
		for b < k && slices.Equal(col, ids[ptr[b]:ptr[b+1]]) {
			b++
		}
		mark(b)
		if len(col) >= 8 {
			for i := 1; i <= 3 && i < b-a; i++ {
				mark(a + i)
				mark(b - i)
			}
			if len(col) <= 10 && a+4 < b {
				mark(a + 4)
			}
		}
		a = b
	}
	g.finish(k, limit)
}

func (g *cutLatticeGrid) finish(k, limit int) {
	tail := k % limit
	g.last = (k / limit) * g.n
	at := 1
	for r := 1; r < limit; r++ {
		if g.offsets[r] != 0 {
			g.offsets[at] = uint16(r)
			at++
			if r <= tail {
				g.last++
			}
		}
	}
	g.offsets[g.n] = uint16(limit)
}

func (g *cutLatticeGrid) next(x, phase int) (int, int) {
	x += int(g.offsets[phase+1] - g.offsets[phase])
	phase++
	if phase == g.n {
		phase = 0
	}
	return x, phase
}

// all selects the original Cut4 objective. The Share4 objectives
// instead choose the cheaper of explicit points and a dictionary.
type cutLatticePrice struct {
	sharePrice
	all bool
}

func (p cutLatticePrice) amount(f, t int) int64 {
	if f == 0 {
		return 0
	}
	if p.all {
		return int64(f) + int64(t) + 5
	}
	unit := int64(p.point) * int64(t)
	if p.guard && t == 2 && f < 11 {
		return int64(f) * unit
	}
	return min(int64(f)*unit, int64(f)*int64(p.reference)+unit+int64(p.fixed))
}

// Difference between the costs of classes of f and f-1 members.
func (p cutLatticePrice) add(f int, t uint16) int {
	if p.all {
		if f == 1 {
			return 6 + int(t)
		}
		return 1
	}
	return p.point*int(t) - p.marginal(f, int(t))
}

type cutLatticeWindow struct {
	shareWindow
	base, head int
}

// Children of the current run cannot be parents in that same run.
// Link them together so extending the run never visits the row IDs again.
func (w *cutLatticeWindow) child(t uint16) int {
	id := w.create(t)
	w.nodes[id].link, w.head = w.head, id
	return id
}

func (w *cutLatticeWindow) begin(column []int, width, stamp uint16, p cutLatticePrice) {
	first := 0
	w.head = 0
	for _, row := range column {
		id := w.owner[row] - w.base
		to := 0
		if id <= 0 {
			// A new row starts with all width positions. Even this
			// first class can be profitable for a run wider than one.
			if first == 0 {
				first = w.child(width)
			}
			to = first
		} else {
			old := &w.nodes[id]
			if old.stamp != stamp {
				if old.members == 1 {
					old.positions += width
					old.link, w.head = w.head, id
					w.cost += int64(p.point) * int64(width)
					continue
				}
				old.stamp = stamp
				old.link = w.child(old.positions + width)
			}
			to = old.link
			w.cost -= int64(p.add(old.members, old.positions))
			old.members--
			if old.members == 0 {
				old.link, w.free = w.free, id
			}
		}
		w.owner[row] = w.base + to
		c := &w.nodes[to]
		c.members++
		w.cost += int64(p.add(c.members, c.positions))
	}
}

func (w *cutLatticeWindow) grow(width uint16, p cutLatticePrice) {
	for id := w.head; id != 0; {
		c := &w.nodes[id]
		if p.all {
			w.cost += int64(width)
		} else {
			w.cost += p.amount(c.members, int(c.positions+width)) - p.amount(c.members, int(c.positions))
		}
		c.positions += width
		id = c.link
	}
}

// cutLattice and shareLattice preserve the cost, block count and complete
// tie order of cutSearch and sharePlan. See docs/CUT_LATTICE.md.
func cutLattice(ptr, ids []int, groups, limit int) ([]int, int64) {
	return latticePlan(ptr, ids, groups, limit, cutLatticePrice{shareStorage(), true})
}

func shareLattice(ptr, ids []int, groups, limit int, price sharePrice) ([]int, int64) {
	if price.arm {
		// The pair-unrolled builder has different parity costs.
		return sharePlan(ptr, ids, groups, limit, price)
	}
	return latticePlan(ptr, ids, groups, limit, cutLatticePrice{price, false})
}

func latticePlan(ptr, ids []int, groups, limit int, p cutLatticePrice) ([]int, int64) {
	k := len(ptr) - 1
	if k == 0 {
		return nil, 0
	}
	limit = min(limit, k)
	var grid cutLatticeGrid
	if p.guard {
		grid.prepareGuard(ptr, ids, limit)
	} else {
		grid.prepare(ptr, ids, limit)
	}
	if grid.n == 1 {
		// Only one possible path through the candidates.
		ends := make([]int, grid.last)
		var cost int64
		for i := range ends {
			x := i * limit
			cost += p.amount(ptr[x+1]-ptr[x], limit)
			ends[i] = x + limit
		}
		return ends, cost
	}
	if grid.n == limit {
		// A candidate at every coordinate. No lattice buffers allocated.
		if p.all {
			return cutSearch(ptr, ids, groups, limit)
		}
		return sharePlan(ptr, ids, groups, limit, p.sharePrice)
	}
	return grid.solve(ptr, ids, groups, limit, p)
}

// Keep the rolling DP tables out of the fallback's stack frame.
func (grid *cutLatticeGrid) solve(ptr, ids []int, groups, limit int, p cutLatticePrice) ([]int, int64) {
	k := len(ptr) - 1
	// One byte per candidate interval. Initially record the starts of
	// real runs. Retired entries will hold predecessor distances instead.
	history := make([]uint8, grid.last)
	peak := 0
	x, phase := 0, 0
	for a := range grid.last {
		if x > 0 && !slices.Equal(ids[ptr[x-1]:ptr[x]], ids[ptr[x]:ptr[x+1]]) {
			history[a] = 1
		}
		peak = max(peak, ptr[min(k, x+limit)]-ptr[x])
		x, phase = grid.next(x, phase)
	}
	if peak == 0 || !p.all && (peak < p.minimum || p.cannotShare(groups, limit)) {
		ends := make([]int, (k+limit-1)/limit)
		for i := range ends {
			ends[i] = k - (len(ends)-1-i)*limit
		}
		return ends, int64(len(ids)) * int64(p.point)
	}
	peak = min(peak, groups)
	if grid.n < 31 {
		peak = min(peak, (1<<grid.n)-1)
	}
	nodes := make([]cutClass, peak+1)
	owner := make([]int, groups)
	var best [256]cutPrefix
	var prev [256]uint8
	x, phase = 0, 0
	base := 0
	for a := range grid.last {
		if a > 0 {
			history[a-1] = prev[uint8(a)]
		}
		prefix := best[uint8(a)]
		best[uint8(a)] = cutPrefix{}
		pieces := prefix.pieces + 1
		// Incrementing the label origin invalidates all old owners
		// without scanning the skipped columns again. Clear before wrap.
		if base > math.MaxInt-peak {
			clear(owner)
			base = 0
		}
		w := cutLatticeWindow{shareWindow: shareWindow{owner: owner, nodes: nodes}, base: base}
		j, r := x, phase
		stop := min(grid.last, a+grid.n)
		for b := a; b < stop; b++ {
			end, next := grid.next(j, r)
			width := uint16(end - j)
			if b == a || history[b] != 0 {
				w.begin(ids[ptr[j]:ptr[j+1]], width, uint16(b-a+1), p)
			} else {
				w.grow(width, p)
			}
			candidate := prefix.cost + w.cost
			at := uint8(b + 1)
			q := &best[at]
			if q.pieces == 0 || candidate < q.cost || candidate == q.cost && pieces < q.pieces {
				*q = cutPrefix{candidate, pieces}
				prev[at] = uint8(b - a)
			}
			j, r = end, next
		}
		base += w.used
		x, phase = grid.next(x, phase)
	}
	history[grid.last-1] = prev[uint8(grid.last)]
	win := best[uint8(grid.last)]
	ends := make([]int, win.pieces)
	for n, a := len(ends), grid.last; n > 0; n-- {
		ends[n-1] = (a/grid.n)*limit + int(grid.offsets[a%grid.n])
		a -= 1 + int(history[a-1])
	}
	return ends, win.cost
}
