package orbit

// Each call destroys the cost matrix. Keep the entering and leaving
// vertices per contraction, not an entire matrix per recursion level.
// Index 0 is the virtual root and never has a parent.
const spaceInfinity int64 = 1 << 60

type spaceTree struct {
	size   int
	cost   []int64
	live   []bool
	parent []int
	mark   []int
	saved  []int
}

func newSpaceTree(n int) *spaceTree {
	k := n + 1
	return &spaceTree{
		size: k, cost: make([]int64, k*k), live: make([]bool, k),
		parent: make([]int, k), mark: make([]int, k),
		saved: make([]int, 3*k*k),
	}
}

func (t *spaceTree) solve() int64 {
	for i := range t.live {
		t.live[i] = true
	}
	return t.contract(t.saved)
}

// A dense Chu-Liu/Edmonds implementation. Contract one cycle at a
// time. Keeping the other costs unchanged makes expansion local.
func (t *spaceTree) contract(saved []int) int64 {
	k := t.size
	var sum int64
	for v := 1; v < k; v++ {
		if !t.live[v] {
			continue
		}
		best := spaceInfinity
		for u, live := range t.live {
			if live && u != v && t.cost[u*k+v] < best {
				best, t.parent[v] = t.cost[u*k+v], u
			}
		}
		if best == spaceInfinity {
			return best
		}
		sum += best
	}
	clear(t.mark)
	c := 0
	for i := 1; i < k; i++ {
		if !t.live[i] {
			continue
		}
		v := i
		for v != 0 && t.mark[v] == 0 {
			t.mark[v] = i
			v = t.parent[v]
		}
		if v != 0 && t.mark[v] == i {
			c = v
			break
		}
	}
	if c == 0 {
		return sum
	}

	old, enter, leave := saved[:k], saved[k:2*k], saved[2*k:3*k]
	sum = 0
	for v := c; ; {
		t.live[v] = false
		old[v] = t.parent[v]
		sum += t.cost[old[v]*k+v]
		v = old[v]
		if v == c {
			break
		}
	}
	// Keep c as the name of the contracted vertex. An entering
	// edge replaces exactly one of the prepaid cycle edges.
	for u, live := range t.live {
		if !live {
			continue
		}
		a, b := spaceInfinity, spaceInfinity
		for v := c; ; {
			if x := t.cost[u*k+v]; x < spaceInfinity {
				x -= t.cost[old[v]*k+v]
				if x < a {
					a, enter[u] = x, v
				}
			}
			if x := t.cost[v*k+u]; x < b {
				b, leave[u] = x, v
			}
			v = old[v]
			if v == c {
				break
			}
		}
		t.cost[u*k+c], t.cost[c*k+u] = a, b
	}
	t.live[c] = true
	rest := t.contract(saved[3*k:])
	if rest == spaceInfinity {
		return rest
	}
	u := t.parent[c]
	for v := 1; v < k; v++ {
		if t.live[v] && t.parent[v] == c {
			t.parent[v] = leave[v]
		}
	}
	for v := c; ; {
		t.live[v] = true
		t.parent[v] = old[v]
		v = old[v]
		if v == c {
			break
		}
	}
	t.parent[enter[u]] = u
	return sum + rest
}
