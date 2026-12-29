package rowsum

// Rectangles partitions *incidences*. All inputs of a partial sum used
// by two rows must lie together in this partition, including the copies
// on both rows. Independent subcircuits each produce one partial result
// per incident row. Connecting b such results costs exactly b-1 additions.
type components struct {
	parent []int // negative tree size at each root
	count  int
}

func partition(n int) components {
	p := components{parent: make([]int, n), count: n}
	for i := range n {
		p.parent[i] = -1
	}
	return p
}
func (p components) root(x int) int {
	for p.parent[x] >= 0 {
		if y := p.parent[x]; p.parent[y] >= 0 {
			p.parent[x] = p.parent[y]
		}
		x = p.parent[x]
	}
	return x
}
func (p *components) merge(x, y int) {
	x, y = p.root(x), p.root(y)
	if x == y {
		return
	}
	if p.parent[x] > p.parent[y] {
		x, y = y, x
	}
	p.parent[x] += p.parent[y]
	p.parent[y] = x
	p.count--
}

// A wedge is a pair of edges incident to the same vertex. Traverse
// wedges from the cheaper side. For each pair of outer vertices keep
// the first wedge only. Every other wedge with those endpoints makes
// a rectangle together with the first. Never store or enumerate all
// rectangles, even when both sides are dense.
func rectangles(a relation, budget *int64, s *Stats) components {
	if *budget <= 0 {
		return components{}
	}
	rows, cols := make([]int, a.rows+1), make([]int, a.cols+1)
	var rw, cw int64
	for _, e := range a.edges {
		rw += int64(rows[e.row+1])
		cw += int64(cols[e.col+1])
		rows[e.row+1]++
		cols[e.col+1]++
	}
	need := min(rw, cw)
	if need > *budget {
		return components{}
	}
	*budget -= need
	s.Wedges += need
	rev := rw < cw
	if rev {
		rows, cols = cols, rows
	}
	for _, xs := range [][]int{rows, cols} {
		for i := 1; i < len(xs); i++ {
			xs[i] += xs[i-1]
		}
	}
	type item struct{ other, index int }
	left, right := make([]item, len(a.edges)), make([]item, len(a.edges))
	for i, e := range a.edges {
		r, x := e.row, e.col
		if rev {
			r, x = x, r
		}
		rows[r+1]--
		cols[x+1]--
		left[rows[r+1]] = item{x, i}
		right[cols[x+1]] = item{r, i}
	}
	rows = append(rows[1:], len(left))
	cols = append(cols[1:], len(right))
	type wedge struct{ stamp, a, b int }
	first := make([]wedge, len(rows)-1)
	p := partition(len(a.edges))
	for r := range first {
		for _, e := range left[rows[r]:rows[r+1]] {
			for _, f := range right[cols[e.other]:cols[e.other+1]] {
				if f.other <= r {
					continue
				}
				w := &first[f.other]
				if w.stamp != r+1 {
					*w = wedge{r + 1, e.index, f.index}
					continue
				}
				p.merge(w.a, w.b)
				p.merge(w.a, e.index)
				p.merge(w.a, f.index)
			}
		}
	}
	return p
}
