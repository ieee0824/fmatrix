package factorgrid

// Loose counts use one integer per node for the lazy addition shared by
// both children. The minimum always includes that node's own lazy value.
// The independent farthest field supports deletion of all guards covering
// the next cut by their release intervals.
type guardNode struct {
	min, lazy, farthest int
}
type guardQueue struct {
	size        int
	nodes       []guardNode
	guards      []pairGuard
	heads, next []int
}

func newGuardQueue(d int, g []pairGuard) guardQueue {
	size := 1
	for size < d {
		size *= 2
	}
	q := guardQueue{size: size, nodes: make([]guardNode, 2*size), guards: g, heads: make([]int, d), next: make([]int, len(g))}
	q.nodes[size].min = len(g) + 1
	for k := size + d; k < 2*size; k++ {
		q.nodes[k].min = len(g) + 1
	}
	// Per left endpoint, the widest release interval comes first.
	// Counting sort on the right endpoint, then prepend to a list.
	ends := make([]int, d)
	for _, v := range g {
		ends[v.last]++
	}
	for i := 1; i < d; i++ {
		ends[i] += ends[i-1]
	}
	ids := make([]int, len(g))
	for i, v := range g {
		ends[v.last]--
		ids[ends[v.last]] = i
	}
	for _, i := range ids {
		v := g[i]
		q.next[i] = q.heads[v.first]
		q.heads[v.first] = i + 1
		q.nodes[size+v.first].farthest = v.last
	}
	for i := size - 1; i > 0; i-- {
		a, b := q.nodes[i*2], q.nodes[i*2+1]
		q.nodes[i].farthest = max(a.farthest, b.farthest)
		q.nodes[i].min = min(a.min, b.min)
	}
	for _, v := range g {
		q.add(1, 0, size-1, v.lo, v.hi, 1)
	}
	return q
}

// Update an inclusive range. No need to push additions to children:
// both the tie break and the choice between children ignore them.
func (q guardQueue) add(i, l, r, lo, hi, value int) {
	here := &q.nodes[i]
	if lo <= l && r <= hi {
		here.min += value
		here.lazy += value
		return
	}
	mid := (l + r) / 2
	if lo <= mid {
		q.add(2*i, l, mid, lo, hi, value)
	}
	if hi > mid {
		q.add(2*i+1, mid+1, r, lo, hi, value)
	}
	here.min = here.lazy + min(q.nodes[2*i].min, q.nodes[2*i+1].min)
}

// Visit each guard once, at the first cut separating its witness
// positions. This also discards both sides of a violated guard.
func (q guardQueue) release(i, l, r, k int) {
	here := &q.nodes[i]
	if l > k || here.farthest < k {
		return
	}
	if l == r {
		for q.heads[l] > 0 {
			j := q.heads[l] - 1
			v := q.guards[j]
			if v.last < k {
				here.farthest = v.last
				return
			}
			q.add(1, 0, q.size-1, v.lo, v.hi, -1)
			q.heads[l] = q.next[j]
		}
		here.farthest = 0
		return
	}
	mid := (l + r) / 2
	q.release(2*i, l, mid, k)
	q.release(2*i+1, mid+1, r, k)
	here.farthest = max(q.nodes[2*i].farthest, q.nodes[2*i+1].farthest)
}

func (q guardQueue) cut() (int, int) {
	i := 1
	for i < q.size {
		i *= 2
		if q.nodes[i].min > q.nodes[i+1].min {
			i++
		}
	}
	k, cost := i-q.size, q.nodes[1].min
	q.release(1, 0, q.size-1, k)
	q.add(1, 0, q.size-1, k, k, len(q.guards)+1)
	return k, cost
}

// The first cut between two leaves is their lowest common ancestor.
// Strict priorities suffice for scheduling the sparse forks, so no
// traversal of a possibly linear-height Cartesian tree is needed.
//
// If a chosen cut has c live guards, any first split of this component
// costs at least ceil(c/2) beyond the distinct crossing pairs. For each
// interval the optimal excess also dominates the sum of the excesses
// on any partition into two intervals. Take the larger bound, never
// the sum of these two overlapping certificates.
func guardOrder(d int, g []pairGuard) (priority []int, excess int) {
	q := newGuardQueue(d, g)
	priority = make([]int, d)
	order := make([]int, d-1)
	local := make([]int, d)
	for i := range order {
		k, c := q.cut()
		order[i] = k
		priority[k] = -i
		local[k] = (c + 1) / 2
	}
	left, right, value := make([]int, d+1), make([]int, d), make([]int, d)
	for i := range d {
		left[i+1] = i
		right[i] = i + 1
	}
	for i := len(order) - 1; i >= 0; i-- {
		k := order[i]
		a, b := left[k], right[k]
		value[a] = max(local[k], value[a]+value[k])
		left[b] = a
		right[a] = b
	}
	return priority, value[0]
}
