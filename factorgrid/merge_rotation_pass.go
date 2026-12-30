package factorgrid

type rotationReport struct {
	before, adds, gaps int
	moves, states      uint64
}

// Process original nodes bottom up. An output with u active inputs
// contributes exactly u-1 gaps, independent of the seed. A child
// restriction's identity does not depend on its parenthesization.
func (tree *rotationTree) improve(entries []mergeEntry, order []int, reach int, inspect func(*rotationGrid)) rotationReport {
	d := len(tree.nodes)
	post, depth := tree.schedule()
	rank := make([]int, d)
	for i := range rank {
		rank[i] = i
	}
	joins, heads, _ := sparseForks(0, entries, order, rank, depth)
	values := make([]int, len(entries)+len(joins))
	grid := rotationGrid{arena: newRotationArena(d, entries, values)}
	report := rotationReport{gaps: len(joins)}
	roots := make([]int, d)
	var raw []rotationPair
	for _, k := range post {
		v := tree.nodes[k]
		if v.left > 0 {
			v.left = roots[v.left]
		}
		if v.right > 0 {
			v.right = roots[v.right]
		}
		head := heads[-depth.values[k]]
		if head == 0 {
			tree.nodes[k] = v
			roots[k] = k
			continue
		}
		raw = raw[:0]
		for j := head; j != 0; {
			p := joins[j-1]
			raw = append(raw, rotationPair{x: values[p.left], y: values[p.right], weight: 1})
			j = p.next
		}
		grid.pairs = grid.arena.group(raw, grid.pairs)
		report.before += len(grid.pairs)
		grid.x.nodes = tree.spine(grid.x.nodes, v.left, true, reach)
		grid.y.nodes = tree.spine(grid.y.nodes, v.right, false, reach)
		grid.x.project(&grid.arena, grid.pairs, true)
		grid.y.project(&grid.arena, grid.pairs, false)
		p, q := len(grid.x.nodes), len(grid.y.nodes)
		grid.cells = rotateSize(grid.cells, p*q)
		report.states += uint64(p * q)
		if min(p, q) <= 2 {
			grid.priceDirect()
		} else {
			grid.priceProjected()
		}
		if inspect != nil {
			inspect(&grid)
		}
		grid.solve()
		root, moves := grid.apply(k, tree.nodes)
		roots[k] = root
		report.moves += uint64(moves)
		report.adds += grid.cells[0].price
		if grid.arena.live != report.adds {
			panic("rotation accounting mismatch")
		}
		for j, i := head, 0; j != 0; i++ {
			values[len(entries)+j-1] = grid.answer[raw[i].class]
			j = joins[j-1].next
		}
	}
	tree.root = roots[tree.root]
	return report
}
