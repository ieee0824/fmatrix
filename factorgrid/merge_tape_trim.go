package factorgrid

// In a topological order a candidate may have at most two earlier
// neighbours (its operands) and at most two later ones (its consumers).
type tapeLinks struct {
	adj [4]int32
	n   int32
}

func (g *tapeLinks) push(i int) { g.adj[g.n] = int32(i); g.n++ }

func (a *tapeGraph) trim(z *MergeTapeLayout) {
	base := a.inputs + len(a.products) + 1
	atom := func(v int) bool { return v < base || a.gates[v-base].keep }
	var g []tapeLinks
	for i := range a.gates {
		v := &a.gates[i]
		if v.uses != 2 || !atom(v.x) || !atom(v.y) {
			continue
		}
		n := len(g)
		v.code = n + 1
		g = append(g, tapeLinks{})
		for _, x := range [2]int{v.x, v.y} {
			if x >= base {
				j := a.gates[x-base].code - 1
				if j >= 0 {
					g[n].push(j)
					g[j].push(n)
					z.Edges++
				}
			}
		}
	}
	z.Candidates = len(g)
	if len(g) == 0 {
		return
	}
	selected, upper := tapeIndependent(g)
	z.Upper = upper
	for i := range a.gates {
		v := &a.gates[i]
		if v.code > 0 && selected[v.code-1] {
			v.keep = false
			z.Extra++
		}
	}
}

// Maximum matching in the bipartite double cover, in shortest-path
// phases. For every i, return the number of copies in a minimum cover.
// A zero label can only be adjacent to a two. The walk is iterative.
func tapeCover(g []tapeLinks) []uint8 {
	n := len(g)
	left, right := make([]int, n), make([]int, n) // positive partners are 1-based
	d := make([]int, n)
	next := make([]int32, n)
	queue := make([]int, 0, n)
	reached := make([]bool, n)
	for {
		clear(reached)
		queue = queue[:0]
		end := n + 1
		for i, v := range left {
			d[i] = n + 1
			if v == 0 {
				d[i] = 0
				queue = append(queue, i)
			}
		}
		for j := 0; j < len(queue); j++ {
			i := queue[j]
			if d[i] >= end {
				break
			}
			for _, r := range g[i].adj[:g[i].n] {
				reached[r] = true
				u := right[r] - 1
				if u < 0 {
					end = d[i] + 1
				} else if d[u] == n+1 {
					d[u] = d[i] + 1
					queue = append(queue, u)
				}
			}
		}
		if end > n {
			labels := make([]uint8, n)
			for i := range n {
				if d[i] > n {
					labels[i]++
				}
				if reached[i] {
					labels[i]++
				}
			}
			return labels
		}
		// Reuse the queue as a DFS path of left vertices. A matched
		// partner of each new vertex determines the intervening right one.
		clear(next)
		for root, x := range left {
			if x != 0 {
				continue
			}
			queue = append(queue[:0], root)
		walk:
			for len(queue) > 0 {
				i := queue[len(queue)-1]
				for next[i] < g[i].n {
					r := int(g[i].adj[next[i]])
					next[i]++
					u := right[r] - 1
					if u < 0 {
						if d[i]+1 != end {
							continue
						}
						for j := len(queue) - 1; j >= 0; j-- {
							v := queue[j]
							right[r] = v + 1
							left[v], r = r+1, left[v]-1
							d[v] = n + 1
						}
						break walk
					}
					if d[u] == d[i]+1 && d[u] < end {
						queue = append(queue, u)
						continue walk
					}
				}
				d[i] = n + 1
				queue = queue[:len(queue)-1]
			}
		}
	}
}

// Take the zero labels. Every component of the one labels has an
// independent-set upper bound of floor(size/2). A bipartite component
// attains it; otherwise keep at least one third by topological colouring.
func tapeIndependent(g []tapeLinks) ([]bool, int) {
	label := tapeCover(g)
	take := make([]bool, len(g))
	upper := 0
	colour := make([]uint8, len(g))
	for i, v := range g {
		if label[i] == 0 {
			take[i] = true
			upper++
			continue
		}
		if label[i] != 1 {
			continue
		}
		var seen [3]bool
		for _, j := range v.adj[:v.n] {
			if int(j) < i && label[j] == 1 {
				seen[colour[j]] = true
			}
		}
		for seen[colour[i]] {
			colour[i]++
		}
	}
	side := make([]int8, len(g))
	var queue []int
	for i := range g {
		if label[i] != 1 || side[i] != 0 {
			continue
		}
		side[i] = 1
		queue = append(queue[:0], i)
		bip := true
		var counts [3]int
		for j := 0; j < len(queue); j++ {
			u := queue[j]
			counts[colour[u]]++
			for _, x := range g[u].adj[:g[u].n] {
				if label[x] != 1 {
					continue
				}
				if side[x] == 0 {
					side[x] = -side[u]
					queue = append(queue, int(x))
				} else if side[u] == side[x] {
					bip = false
				}
			}
		}
		t := 0
		for j, size := range counts {
			if size > counts[t] {
				t = j
			}
		}
		upper += len(queue) / 2
		for _, u := range queue {
			if bip {
				take[u] = side[u] == 1
			} else {
				take[u] = colour[u] == uint8(t)
			}
		}
		if !bip {
			for _, u := range queue {
				free := true
				for _, x := range g[u].adj[:g[u].n] {
					if take[x] {
						free = false
						break
					}
				}
				if free {
					take[u] = true
				}
			}
		}
	}
	return take, upper
}
