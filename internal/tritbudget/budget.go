// Package tritbudget chooses one retained left representation per tile.
// The caller filters per-tile scratch limits and supplies additive costs.
package tritbudget

import (
	"cmp"
	"errors"
	"math/bits"
	"slices"
	"sort"
)

// Option is a complete candidate for a single tile. Both fields must be
// nonnegative. Include representation-specific padding in Bytes.
type Option struct {
	Bytes int64
	Cost  int64
}

// Plan uses zero-based indexes into the original per-tile option lists.
// LowerBound <= optimum cost <= Cost. Exact proves minimal cost and then
// minimal bytes at that cost. Cost == LowerBound alone proves the cost.
type Plan struct {
	Choice     []int
	Bytes      int64
	Cost       int64
	LowerBound int64
	Exact      bool
}

var (
	ErrInvalid    = errors.New("tritbudget: negative value or nonpositive limit")
	ErrInfeasible = errors.New("tritbudget: no selection fits the budget")
	ErrOverflow   = errors.New("tritbudget: no representable feasible cost found")
)

// Choose finds the minimum cost within budget. The Pareto frontier can
// become large. Use Bounded when memory for planning is constrained.
func Choose(tiles [][]Option, budget int64) (Plan, error) {
	return solve(tiles, budget, 0)
}

// Bounded retains at most limit partial selections after each tile.
// limit must be positive. All input choices, not only the retained ones,
// contribute to the certificate. If every feasible cost found overflows
// int64, ErrOverflow is returned. Choose can distinguish that case from an
// in-range optimum missed by a narrow search.
func Bounded(tiles [][]Option, budget int64, limit int) (Plan, error) {
	if limit < 1 {
		return Plan{}, ErrInvalid
	}
	return solve(tiles, budget, limit)
}

// Sums greater than MaxInt64 cannot be part of a representable optimum.
// Saturate exactly at 1<<63, including in a tree node that may later shrink.
const infinity uint64 = 1 << 63

func add(a, b uint64) uint64 {
	if a >= infinity-b {
		return infinity
	}
	return a + b
}

type point struct{ size, cost uint64 }

func (a point) better(b point) bool {
	return a.cost < b.cost || a.cost == b.cost && a.size < b.size
}

type choice struct {
	point
	id   int
	drop int // leaf to remove from the relaxation, or zero
}

type edge struct {
	point    // extra bytes and reduction in cost
	tile, to int
	chain    int // first edge in a run of ordered binary upgrades
}

// Compare two strictly positive reductions per byte, greatest first.
// Cross products of input costs and sizes may require 126 bits.
func slope(a, b point) int {
	ah, al := bits.Mul64(a.cost, b.size)
	bh, bl := bits.Mul64(b.cost, a.size)
	if ah != bh {
		return cmp.Compare(bh, ah)
	}
	return cmp.Compare(bl, al)
}

func delta(a, b choice) point {
	return point{b.size - a.size, a.cost - b.cost}
}

func pareto(opts []Option, budget uint64) []choice {
	all := make([]choice, 0, len(opts))
	for i, a := range opts {
		if uint64(a.Bytes) <= budget {
			all = append(all, choice{point: point{uint64(a.Bytes), uint64(a.Cost)}, id: i})
		}
	}
	slices.SortFunc(all, func(a, b choice) int {
		if a.size != b.size {
			return cmp.Compare(a.size, b.size)
		}
		if a.cost != b.cost {
			return cmp.Compare(a.cost, b.cost)
		}
		return cmp.Compare(a.id, b.id)
	})
	out := all[:0]
	for _, a := range all {
		if len(out) == 0 || a.cost < out[len(out)-1].cost {
			out = append(out, a)
		}
	}
	return out
}

// The lower convex envelope is used only for the relaxation. An integer
// optimum may use an option strictly above this envelope.
func hull(opts []choice, work []int) []int {
	ids := work[:0]
	for j := range opts {
		for len(ids) >= 2 {
			a, b := ids[len(ids)-2], ids[len(ids)-1]
			if slope(delta(opts[a], opts[b]), delta(opts[b], opts[j])) < 0 {
				break
			}
			ids = ids[:len(ids)-1]
		}
		ids = append(ids, j)
	}
	return ids
}

type market struct {
	groups  [][]choice
	edges   []edge
	tree    []point
	floor   uint64 // sum of minimum costs of unprocessed tiles
	longest int    // length of the longest multi-tile binary run
}

func (m *market) pull(i int) {
	a, b := m.tree[2*i], m.tree[2*i+1]
	m.tree[i] = point{add(a.size, b.size), add(a.cost, b.cost)}
}

func (m *market) remove(opts []choice) {
	m.floor -= opts[len(opts)-1].cost
	for _, v := range opts {
		if i := v.drop; i > 0 {
			m.tree[i] = point{}
			for i /= 2; i > 0; i /= 2 {
				m.pull(i)
			}
		}
	}
}

func newMarket(groups [][]choice, n, largest int) market {
	m := market{groups: groups, edges: make([]edge, 0, n-len(groups))}
	work := make([]int, largest)
	for i, row := range groups {
		m.floor = add(m.floor, row[len(row)-1].cost)
		ids := hull(row, work)
		for j := 1; j < len(ids); j++ {
			from, to := ids[j-1], ids[j]
			m.edges = append(m.edges, edge{point: delta(row[from], row[to]), tile: i, to: to})
		}
	}
	slices.SortFunc(m.edges, func(a, b edge) int {
		if c := slope(a.point, b.point); c != 0 {
			return c
		}
		// Keep interchangeable binary upgrades in a single run.
		if c := cmp.Compare(len(groups[a.tile]), len(groups[b.tile])); c != 0 {
			return c
		}
		if c := cmp.Compare(a.size, b.size); c != 0 {
			return c
		}
		return cmp.Compare(a.tile, b.tile)
	})
	leaves := 1
	for leaves < len(m.edges) {
		leaves *= 2
	}
	m.tree = make([]point, 2*leaves)
	for i, e := range m.edges {
		m.edges[i].chain = i
		if i > 0 && len(groups[e.tile]) == 2 {
			p := m.edges[i-1]
			if len(groups[p.tile]) == 2 && p.size <= e.size && p.cost >= e.cost {
				m.edges[i].chain = p.chain
				m.longest = max(m.longest, i-p.chain+1)
			}
		}
		m.tree[leaves+i] = e.point
		groups[e.tile][e.to].drop = leaves + i
	}
	for i := leaves - 1; i >= 1; i-- {
		m.pull(i)
	}
	return m
}

type estimate struct {
	low, feasible point
	cut           int // first upgrade not fully paid; len(edges) if all fit
}

// scaled computes a*b/d. The call sites bound the quotient to one word.
func scaled(a, b, d uint64, up bool) uint64 {
	hi, lo := bits.Mul64(a, b)
	q, r := bits.Div64(hi, lo, d)
	if up && r != 0 {
		q++
	}
	return q
}

// Adjacent live edge strictly before (side=0) or after (side=1) index.
// A zero point means there is no such edge.
func (m *market) neighbor(index, side int) point {
	leaves := len(m.tree) / 2
	for i := index + leaves; i > 1; i /= 2 {
		if i&1 == side || m.tree[i^1].size == 0 {
			continue
		}
		j := i ^ 1
		for j < leaves {
			j = 2*j + (1 - side)
			if m.tree[j].size == 0 {
				j ^= 1
			}
		}
		return m.tree[j]
	}
	return point{}
}

// Binary upgrades in a run cost successively more bytes and save
// successively less. A prefix is optimal for each possible count.
func (m *market) runEnd(cut int) int {
	first := m.edges[cut].chain
	return cut + sort.Search(len(m.edges)-cut-1, func(j int) bool { return m.edges[cut+1+j].chain != first })
}

// Remove one tile or a whole run. For a run the DP option index is the
// number of upgrades, and only one predecessor is needed for all its tiles.
func (m *market) expand(cut int, work []choice) []choice {
	e := m.edges[cut]
	last := m.runEnd(cut)
	if e.chain == last {
		row := m.groups[e.tile]
		m.remove(row)
		return row
	}
	run := m.edges[e.chain : last+1]
	work = work[:len(run)+1]
	work[0].size = 0
	var cost uint64
	for j, v := range run {
		row := m.groups[v.tile]
		m.remove(row)
		cost = add(cost, row[1].cost)
		work[j+1].size = add(work[j].size, v.size)
	}
	work[len(run)].cost = cost
	for j := len(run) - 1; j >= 0; j-- {
		work[j].cost = add(work[j+1].cost, run[j].cost)
	}
	return work
}

// Given a paid prefix, buy the remaining convex upgrades in slope order.
// Stop before the first fractional edge for an integer solution. Tighten
// the lower bound by insisting on an integer option for just this tile.
// The preceding and following slopes bound the cost of any imbalance.
func (m *market) quote(prefix point, capacity uint64) estimate {
	remain := capacity - prefix.size
	base := add(prefix.cost, m.floor)
	if m.tree[1].size <= remain {
		best := point{prefix.size + m.tree[1].size, base}
		return estimate{best, best, len(m.edges)}
	}
	i := 1
	leaves := len(m.tree) / 2
	for i < leaves {
		left, right := m.tree[2*i], m.tree[2*i+1]
		if left.size <= remain {
			remain -= left.size
			i = 2*i + 1
		} else {
			// The right subtree is wholly unpaid. No later subtraction
			// relies on these saturated sums.
			base = add(base, right.cost)
			i *= 2
		}
	}
	cut := i - leaves
	e := m.edges[cut]
	row := m.groups[e.tile]
	last := cut
	if len(row) == 2 {
		last = m.runEnd(cut)
	}
	before, after := m.neighbor(e.chain, 0), m.neighbor(last, 1)
	l, r := e.to-1, e.to
	for l > 0 && row[l].drop == 0 {
		l--
	}
	start := capacity - remain
	best := point{start, add(base, e.cost)}
	low := best
	// Earlier or later options cannot improve these supporting lines.
	other := start - row[l].size
	room := capacity - other
	for _, v := range row[l : r+1] {
		charge := v.cost - row[r].cost
		size := other + v.size
		if v.size <= room {
			if after.size != 0 {
				// Surplus bytes save at most the next slope times the
				// surplus. Convexity bounds this by charge.
				save := scaled(room-v.size, after.cost, after.size, false)
				charge -= save
				size += scaled(save, after.size, after.cost, true)
			}
		} else {
			deficit := v.size - room
			// Undo at least deficit bytes of previously paid upgrades.
			// Skip the option if even its full gain cannot cover that.
			if before.size == 0 || deficit > other-prefix.size || slope(before, point{deficit, e.cost - charge}) < 0 {
				continue
			}
			tax := scaled(deficit, before.cost, before.size, true)
			charge += tax
			size -= min(other-prefix.size, scaled(tax, before.size, before.cost, false))
		}
		if p := (point{size, add(base, charge)}); p.better(low) {
			low = p
		}
	}
	return estimate{low, best, cut}
}

type link struct{ prev, option int }

type step struct {
	point
	link
}

// Each translated copy of the previous frontier is already in increasing
// byte order. The min-heap holds one cursor per choice of the next tile.
func earlier(a, b step) bool {
	if a.size != b.size {
		return a.size < b.size
	}
	if a.cost != b.cost {
		return a.cost < b.cost
	}
	return a.option < b.option
}

func down[T any](a []T, i int, before func(T, T) bool) {
	for i < len(a)/2 {
		j := i*2 + 1
		if j+1 < len(a) && before(a[j+1], a[j]) {
			j++
		}
		if !before(a[j], a[i]) {
			return
		}
		a[i], a[j] = a[j], a[i]
		i = j
	}
}

type branch struct {
	step
	low   point
	pivot int
}

func worse(a, b branch) bool {
	if a.low != b.low {
		return b.low.better(a.low)
	}
	return earlier(b.step, a.step)
}

// Append to a maximum heap, with capacity never larger than limit.
// limit==0 is the unbounded exact solver.
func keep(a []branch, x branch, limit int, lost *point) []branch {
	if limit > 0 && len(a) == limit {
		if worse(a[0], x) {
			x, a[0] = a[0], x
			down(a, 0, worse)
		}
		if x.low.better(*lost) {
			*lost = x.low
		}
		return a
	}
	if limit > 0 && len(a) == cap(a) {
		n := min(limit, 1+2*cap(a))
		larger := make([]branch, len(a), n)
		copy(larger, a)
		a = larger
	}
	a = append(a, x)
	if limit > 0 {
		for j := len(a) - 1; j > 0; {
			i := (j - 1) / 2
			if !worse(a[j], a[i]) {
				break
			}
			a[i], a[j] = a[j], a[i]
			j = i
		}
	}
	return a
}

type solution struct {
	point
	cut, depth int
	last       link
}

func solve(tiles [][]Option, budget int64, limit int) (Plan, error) {
	if budget < 0 {
		return Plan{}, ErrInvalid
	}
	for _, row := range tiles {
		for _, v := range row {
			if v.Bytes < 0 || v.Cost < 0 {
				return Plan{}, ErrInvalid
			}
		}
	}
	capacity := uint64(budget)
	groups := make([][]choice, len(tiles))
	for i, row := range tiles {
		opts := pareto(row, uint64(budget))
		if len(opts) == 0 || opts[0].size > capacity {
			return Plan{}, ErrInfeasible
		}
		capacity -= opts[0].size
		groups[i] = opts
	}
	// From here on use bytes above the mandatory minimum of every tile.
	count, largest := 0, 0
	for i, row := range groups {
		base := row[0].size
		end := 0
		for j := range row {
			row[j].size -= base
			if row[j].size > capacity {
				break
			}
			end++
		}
		groups[i] = row[:end]
		count += end
		largest = max(largest, end)
	}
	book := newMarket(groups, count, largest)
	root := book.quote(point{}, capacity)
	if root.low.cost == infinity {
		return Plan{}, ErrOverflow
	}
	best := solution{point: root.feasible, cut: root.cut}
	lost := point{cost: infinity}
	front := []point{{}}
	var order []int
	var history [][]link
	var work []choice
	var streams []step
	if root.low.better(best.point) {
		order = make([]int, 0, len(groups))
		history = make([][]link, 0, len(groups))
		if book.longest > 0 {
			work = make([]choice, book.longest+1)
		}
		streams = make([]step, 0, max(largest, len(work)))
	}
	var next []branch
	pivot := root.cut
	lower := root.low
	for lower.better(best.point) {
		// Expand the tile at the fractional boundary of the most promising
		// live prefix. This order is common to the entire layer.
		order = append(order, pivot)
		opts := book.expand(pivot, work)
		streams = streams[:0]
		for j, v := range opts {
			if v.size > capacity-front[0].size {
				break
			}
			streams = append(streams, step{
				point{front[0].size + v.size, add(front[0].cost, v.cost)}, link{0, j},
			})
		}
		// First elements of the streams are ordered by option size,
		// so they already satisfy the min-heap condition.
		next = next[:0]
		cheapest := infinity
		for len(streams) > 0 {
			cur := streams[0]
			j, i := cur.option, cur.prev+1
			if i < len(front) && opts[j].size <= capacity-front[i].size {
				streams[0] = step{
					point{front[i].size + opts[j].size, add(front[i].cost, opts[j].cost)}, link{i, j},
				}
			} else {
				streams[0] = streams[len(streams)-1]
				streams = streams[:len(streams)-1]
			}
			down(streams, 0, earlier)
			if cur.cost >= cheapest {
				continue
			}
			cheapest = cur.cost
			q := book.quote(cur.point, capacity)
			// This child also obeys the lower bound for the whole
			// previous live frontier, even if its own pivot is different.
			if q.low.better(lower) {
				q.low = lower
			}
			if q.feasible.better(best.point) {
				best = solution{q.feasible, q.cut, len(order), cur.link}
			}
			if q.low.better(best.point) {
				next = keep(next, branch{cur, q.low, q.cut}, limit, &lost)
			}
		}
		if len(next) == 0 {
			break
		}
		slices.SortFunc(next, func(a, b branch) int { return cmp.Compare(a.size, b.size) })
		if cap(front) < len(next) {
			front = make([]point, len(next))
		} else {
			front = front[:len(next)]
		}
		layer := make([]link, len(next))
		lower = point{cost: infinity}
		for j, v := range next {
			front[j] = v.point
			layer[j] = v.link
			if v.low.better(lower) {
				lower, pivot = v.low, v.pivot
			}
		}
		history = append(history, layer)
	}
	if best.cost == infinity {
		return Plan{}, ErrOverflow
	}
	// Recreate the greedy completion at the moment the incumbent arose,
	// then overwrite just those tiles which at that time were fixed.
	out := make([]int, len(groups))
	for i, row := range groups {
		out[i] = row[0].id
	}
	for _, e := range book.edges[:best.cut] {
		out[e.tile] = groups[e.tile][e.to].id
	}
	at := best.last
	for d := best.depth - 1; d >= 0; d-- {
		pivot := order[d]
		e := book.edges[pivot]
		last := book.runEnd(pivot)
		if e.chain == last {
			out[e.tile] = groups[e.tile][at.option].id
		} else {
			for j, f := range book.edges[e.chain : last+1] {
				x := 0
				if j < at.option {
					x = 1
				}
				out[f.tile] = groups[f.tile][x].id
			}
		}
		if d > 0 {
			at = history[d-1][at.prev]
		}
	}
	return Plan{
		Choice: out, Bytes: budget - int64(capacity-best.size), Cost: int64(best.cost),
		LowerBound: int64(min(lost.cost, best.cost)), Exact: !lost.better(best.point),
	}, nil
}
