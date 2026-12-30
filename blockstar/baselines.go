package blockstar

// Compare cheap rules under exactly the same layout and arithmetic.
// Degree is static, so an endpoint chosen earlier never changes the
// preference of a later edge. Ties go to the row. PerKind makes a
// single decision per distinct pattern, including scale and edge costs.
func (g Grid) simple(p Options, u, v int, ends []places) []int {
	out := make([]int, len(ends))
	if p.Rule == Degree {
		d := make([]int, u+v)
		for _, e := range ends {
			d[e.l]++
			d[u+e.r]++
		}
		for i, e := range ends {
			out[i] = e.l
			if d[e.l] < d[u+e.r] {
				out[i] = u + e.r
			}
		}
		return out
	}
	h, w := uint64(g.Height), uint64(g.Width)
	a := uint64(p.Multiply)*h*w + uint64(p.Add)*w*(h-1)
	b := uint64(p.Multiply)*h*w + uint64(p.Add)*h*(w-1)
	type price struct{ row, col uint64 }
	costs := make(map[int]price)
	seen := make([]bool, u+v)
	for i, e := range ends {
		block := g.Blocks[i]
		z := costs[block.Kind]
		left, right := edgeCost(g, block, p)
		z.row += left
		z.col += right
		if !seen[e.l] {
			z.row += a
			seen[e.l] = true
		}
		if !seen[u+e.r] {
			z.col += b
			seen[u+e.r] = true
		}
		costs[block.Kind] = z
	}
	for i, e := range ends {
		z := costs[g.Blocks[i].Kind]
		out[i] = e.l
		if z.row > z.col {
			out[i] = u + e.r
		}
	}
	return out
}

// Classic greedy set cover: remove a remaining star of maximum
// degree. Vertices of equal degree form a doubly linked list. A
// degree only decreases, and the cursor never needs to go back up.
func peel(u, v int, edges []places) []int {
	adj := make([][]int, u+v)
	for i, e := range edges {
		adj[e.l] = append(adj[e.l], i)
		adj[u+e.r] = append(adj[u+e.r], i)
	}
	heads := make([]int, len(edges)+1)
	type pos struct{ prev, next, deg int }
	posn := make([]pos, len(adj)+1) // node zero is the list terminator
	insert := func(i, d int) {
		j := heads[d]
		posn[i] = pos{0, j, d}
		if j != 0 {
			posn[j].prev = i
		}
		heads[d] = i
	}
	for i := len(adj) - 1; i >= 0; i-- {
		insert(i+1, len(adj[i]))
	}
	dec := func(i int) {
		p := posn[i]
		if p.prev == 0 {
			heads[p.deg] = p.next
		} else {
			posn[p.prev].next = p.next
		}
		if p.next != 0 {
			posn[p.next].prev = p.prev
		}
		if p.deg > 1 {
			insert(i, p.deg-1)
		}
	}
	owner := make([]int, len(edges))
	for d := len(edges); d > 0; d-- {
		for heads[d] != 0 {
			star := heads[d] - 1
			for _, j := range adj[star] {
				if owner[j] != 0 {
					continue
				}
				owner[j] = star + 1
				e := edges[j]
				dec(e.l + 1)
				dec(u + e.r + 1)
			}
		}
	}
	for i := range owner {
		owner[i]--
	}
	return owner
}
