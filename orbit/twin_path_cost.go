package orbit

// The three possible actions are the virtual parent, a positive
// predecessor, or a negative predecessor. Counts exclude transfers.
type twinPathCost struct {
	root, plus, minus int32
}

func (v *twinPathCost) add(x, prev int64) {
	if x != 0 {
		v.root++
	}
	if x != prev {
		v.plus++
	}
	if x != -prev {
		v.minus++
	}
}

func (v twinPathCost) choose() (price int, link, negative bool) {
	j := min(v.plus, v.minus)
	if v.root <= j {
		return 2 * int(v.root), false, false
	}
	return 2*int(j) + 1, true, v.minus < v.plus
}

// For a fixed opposite direction, the first two parameters x, up
// form a difference on that direction. The preceding vertex on the
// axis to optimize has the pair left, diagonal. Accumulate all five
// candidate prices simultaneously.
func (p *twinPathAxis) tally(id int, vote twinPathVotes, x, up, left, diagonal int64) {
	scores := &p.costs[id]
	plus, previousPlus := x-up, left-diagonal
	minus, previousMinus := x+up, left+diagonal
	scores[twinPathPositive].add(plus, previousPlus)
	for mode := twinPathPolarity; mode <= twinPathChanges; mode++ {
		if vote.negative(mode) {
			scores[mode].add(minus, previousMinus)
		} else {
			scores[mode].add(plus, previousPlus)
		}
	}
	scores[twinPathRoot].add(x, left)
}

// Score both orientations and all seeds in a single traversal.
func twinPathEvaluate(a []int64, n int, r, c *twinPathAxis) {
	r.costs = make([][twinPathChoices]twinPathCost, len(r.order))
	c.costs = make([][twinPathChoices]twinPathCost, len(c.order))
	for i, row := range r.order {
		var left, diagonal int64
		for _, col := range c.order {
			x := a[row*n+col]
			var up int64
			if i > 0 {
				up = a[r.order[i-1]*n+col]
			}
			c.tally(col, r.votes[row], x, up, left, diagonal)
			r.tally(row, c.votes[col], x, left, up, diagonal)
			left, diagonal = x, up
		}
	}
}

func (p *twinPathAxis) fixedPrice(mode int) int {
	if mode == twinPathRoot {
		return 0
	}
	return len(p.order) - 1
}

func (p *twinPathAxis) bestPrice(mode int) int {
	sum := 0
	for i := range p.costs {
		price, _, _ := p.costs[i][mode].choose()
		sum += price
	}
	return sum
}

func (p *twinPathAxis) fixedShape(mode int) twinShape {
	size := len(p.order)
	t := twinShape{order: p.order, parent: make([]int, size), negative: make([]bool, size)}
	for i, id := range p.order {
		t.parent[id] = -1
		if i > 0 && mode != twinPathRoot {
			t.parent[id] = p.order[i-1]
			t.negative[id] = p.votes[id].negative(mode)
		}
	}
	return t
}

func (p *twinPathAxis) bestShape(mode int) twinShape {
	t := p.fixedShape(twinPathRoot)
	for i, id := range p.order {
		_, link, negative := p.costs[id][mode].choose()
		if i > 0 && link {
			t.parent[id] = p.order[i-1]
			t.negative[id] = negative
		}
	}
	return t
}

// One last coordinate step optimizes the first axis including its
// cuts, given the other axis selected during the search. It cannot
// increase price. Both shapes use physical indices.
func twinPathRefit(a []int64, step, stride int, axis, fixed twinShape) int {
	prev := -1
	total := 0
	for _, id := range axis.order {
		var cost twinPathCost
		for j, parent := range fixed.parent {
			x := twinDelta(a, id*step, j, parent, stride, fixed.negative[j])
			var y int64
			if prev >= 0 {
				y = twinDelta(a, prev*step, j, parent, stride, fixed.negative[j])
			}
			cost.add(x, y)
		}
		value, link, negative := cost.choose()
		axis.parent[id] = -1
		if link {
			axis.parent[id] = prev
		}
		axis.negative[id] = negative
		total += value
		prev = id
	}
	return total
}
