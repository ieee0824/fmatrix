//go:build armprobe || chainbench

package blockdot

import (
	"math"
	"math/bits"
)

// A path at budget b spends at most minimumCapacity[j]+b halfwords
// at endpoint j. The slack consumed by any edge is nonnegative.
// For an interval the best changes are a prefix of the 1, 2, 3 moves.
func (p shareProfile) relax(dst, src, queue []int, shift int) {
	base := p.access
	for i, count := range p.moves {
		if shift >= len(dst) {
			break
		}
		if count == 0 {
			if i == 0 {
				for x := 0; x < len(dst)-shift; x++ {
					dst[shift+x] = min(dst[shift+x], base+src[x])
				}
			}
			continue
		}
		step, gain := i+1, 3-i
		for r := 0; r < step; r++ {
			head, tail := 0, 0
			for m, x := 0, r; x < len(dst)-shift; m, x = m+1, x+step {
				for head < tail && queue[head] < m-count {
					head++
				}
				key := src[x] + m*gain
				for head < tail {
					last := queue[tail-1]
					if src[r+last*step]+last*gain < key {
						break
					}
					tail--
				}
				queue[tail] = m
				tail++
				q := queue[head]
				dst[x+shift] = min(dst[x+shift], base+src[r+q*step]-(m-q)*gain)
			}
		}
		base -= count * gain
		shift += count * step
	}
}

type budgetPath struct {
	ptr, ids         []int
	w                *classSweep
	cap              []int
	maxExtra, stride int
	table            []int
}

// Find both endpoints of the frontier without allocating a budget table.
// Ties at minimum traffic favor the smaller capacity.
func newBudgetPath(ptr, ids []int, groups int) *budgetPath {
	p := &budgetPath{ptr: ptr, ids: ids, w: newClassSweep(groups, nil), cap: make([]int, len(ptr))}
	type endpoint struct{ access, capacity int }
	var efficient [257]endpoint
	for j := 1; j < len(ptr); j++ {
		q := endpoint{math.MaxInt, math.MaxInt}
		p.cap[j] = math.MaxInt
		p.w.sweep(ptr, ids, j, 256, func(i int) {
			r := p.w.profile
			p.cap[j] = min(p.cap[j], p.cap[i]+r.capacity)
			a, c := r.access, r.capacity
			for n, x := range r.moves {
				a -= x * (3 - n)
				c += x * (1 + n)
			}
			prefix := efficient[i%257]
			a += prefix.access
			c += prefix.capacity
			if a < q.access || a == q.access && c < q.capacity {
				q = endpoint{a, c}
			}
		})
		efficient[j%257] = q
	}
	k := len(ptr) - 1
	p.maxExtra = efficient[k%257].capacity - p.cap[k]
	return p
}

func (p *budgetPath) row(j int) []int {
	return p.table[j*p.stride : (j+1)*p.stride]
}

// traceBytes limits the variable table plus its monotone queue.
// Recompute the few traversed edges on the way back instead of keeping
// a predecessor and three move counts for every cell of the table.
func (p *budgetPath) fill(extra, traceBytes int) bool {
	if extra < 0 || traceBytes < 0 {
		return false
	}
	p.stride = min(extra, p.maxExtra) + 1
	if p.stride > traceBytes/(bits.UintSize/8)/(len(p.ptr)+1) {
		return false
	}
	cells := make([]int, p.stride*(len(p.ptr)+1))
	queue := cells[:p.stride]
	p.table = cells[p.stride:]
	for j := 1; j < len(p.ptr); j++ {
		dst := p.row(j)
		for i := range dst {
			dst[i] = math.MaxInt
		}
		p.w.sweep(p.ptr, p.ids, j, 256, func(i int) {
			edge := p.w.profile
			edge.relax(dst, p.row(i), queue, p.cap[i]+edge.capacity-p.cap[j])
		})
	}
	return true
}

type budgetCut struct {
	end   int
	moves [3]int
}

func (p *budgetPath) recover() ([]int, [][3]int, int, int) {
	j, b := len(p.ptr)-1, p.stride-1
	value := p.row(j)[b]
	for b > 0 && p.row(j)[b-1] == value {
		b--
	}
	cost := p.cap[j] + b
	var path []budgetCut
	for j > 0 {
		next, remaining := -1, 0
		target := p.row(j)[b]
		step := budgetCut{end: j}
		p.w.sweep(p.ptr, p.ids, j, 256, func(i int) {
			edge := p.w.profile
			x := b + p.cap[j] - p.cap[i] - edge.capacity
			if x < 0 {
				return
			}
			a := edge.access
			var taken [3]int
			for d := 0; d <= 3; {
				if a+p.row(i)[x] == target {
					// The sweep visits smaller starting positions last.
					next, remaining, step.moves = i, x, taken
					break
				}
				if d == 3 {
					break
				}
				if taken[d] == edge.moves[d] {
					d++
					continue
				}
				if x <= d {
					break
				}
				x -= d + 1
				a -= 3 - d
				taken[d]++
			}
		})
		if next < 0 {
			panic("blockdot: missing budget predecessor")
		}
		path = append(path, step)
		j, b = next, remaining
	}
	ends, moves := make([]int, len(path)), make([][3]int, len(path))
	for i, c := range path {
		ends[len(path)-1-i], moves[len(path)-1-i] = c.end, c.moves
	}
	return ends, moves, cost, value
}

// A single quota per move type suffices; all classes of that type
// contribute the same change. Consume it deterministically in path order.
func budgetChooser(moves [][3]int) shareDecisions {
	return func(block int, pool []cutNode, path, active []int) {
		left := moves[block]
		for _, g := range active {
			pool[path[g]].child = 0
		}
		for _, g := range active {
			x := &pool[path[g]]
			if x.child != 0 {
				continue
			}
			x.child = 1
			share, d := classMove(-x.slot, x.terms)
			if d > 0 && left[d-1] > 0 {
				left[d-1]--
				share = !share
			}
			if !share {
				x.slot = 0
			}
		}
		if left != [3]int{} {
			panic("blockdot: unused class move")
		}
	}
}

// TryBudgetShare4 minimizes logical array traffic in the fixed-order
// family under limitBytes of packed arrays plus product work. It returns
// nil for an invalid shape, an impossible budget, an oversized trace or
// a selected plan that does not fit the 16-bit dictionary. traceBytes
// limits only the extra DP table and queue, not all preparation memory.
func TryBudgetShare4(src []int8, m, k, limitBytes, traceBytes int) *Share4 {
	return budgetShare4(src, m, k, limitBytes, traceBytes, 0)
}

// TryTradeShare4 targets either minimum storage, or the last capacity
// before the global access minimum. Round down when the caller's table
// budget is tight. traceCells counts native-width ints, not bytes.
func TryTradeShare4(src []int8, m, k, traceCells int, near bool) *Share4 {
	if traceCells < 0 || traceCells > math.MaxInt/(bits.UintSize/8) {
		return nil
	}
	target := 1
	if near {
		target = 2
	}
	return budgetShare4(src, m, k, math.MaxInt, traceCells*(bits.UintSize/8), target)
}

func budgetShare4(src []int8, m, k, limitBytes, traceBytes, target int) *Share4 {
	if !cutShape(src, m, k) || limitBytes < 4*m || traceBytes < 0 {
		return nil
	}
	ptr, ids, hdr := cutColumns(src, m, k)
	groups := make([]shareGroup, len(hdr))
	for _, g := range ids {
		groups[g].items++
	}
	slots := 0
	for _, g := range groups {
		slots += max(1, (g.items+shareChunk-1)/shareChunk)
	}
	if limitBytes < 4*slots {
		return nil
	}
	path := newBudgetPath(ptr, ids, len(hdr))
	if target != 0 {
		extra := 0
		if target == 2 {
			extra = max(0, min(path.maxExtra-1, traceBytes/(bits.UintSize/8)/(k+2)-1))
		}
		limitBytes = 4*slots + 2*(path.cap[k]+extra)
	}
	if !path.fill((limitBytes-4*slots)/2-path.cap[k], traceBytes) {
		return nil
	}
	ends, moves, c, a := path.recover()
	out := &Share4{table: Cut4{m: m, k: k}}
	if !out.encodeSelected(ptr, ids, ends, hdr, groups, sharePrice{}, budgetChooser(moves)) {
		return nil
	}
	d, t, v, u := len(out.table.size), len(out.table.positions), len(out.table.refs), len(out.direct)
	if out.Bytes()+4*out.WorkLen4() != 4*slots+2*c || 4*slots+2*c > limitBytes || a != 5*(d+v)+3*(t+u) {
		panic("blockdot: budget changed on emission")
	}
	return out
}
