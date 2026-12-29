package factorgrid

// CompileJoint optimizes the order and the binary boundary choices
// together. The objectives and capacity are those of CompileExtra.
// The search includes both CompileExtra and CompileReweighted.
// Time O(m*n+k*p*q) for k axes of the p by q core. Its additional
// space is linear in the endpoints and the permitted live size.
// This is not an optimum over individual, state-specific divisors.
func CompileJoint(a []int64, m, n int, goal Objective, extra int) (*Matrix, error) {
	return compilePlanned(a, m, n, goal, extra, jointMoves)
}

func movableOrder(axes []Axis) bool {
	row, col := false, false
	for _, a := range axes {
		if row && a.Cols > 2 || col && a.Rows > 2 {
			return true
		}
		row = row || a.Rows > 2
		col = col || a.Cols > 2
	}
	return false
}

type jointCosts [][2]price

func (dp jointCosts) extend(from, i, ops int, edge transitions, goal Objective) {
	to := from | 1<<i
	for a, x := range dp[from] {
		if x.last < 0 {
			continue
		}
		for b, v := range edge[a] {
			if v == forbidden {
				continue
			}
			y := price{x.ops + ops, x.bytes + v, 2*i + a}
			if y.before(dp[to][b], goal) {
				dp[to][b] = y
			}
		}
	}
}

// Sweep subsets in topological order. With two input digits and
// more than two output digits, charge the arc on arrival via its
// transpose. Relax all such arrivals before any departure.
func jointOrder(d core, l Layout, goal Objective, limit int) ([]int, []int, *crossing, price) {
	k := len(l.Axes)
	dp := make(jointCosts, 1<<k)
	for i := range dp {
		dp[i][0].last = -1
		dp[i][1].last = -1
	}
	dp[0][0] = price{}
	full := len(dp) - 1
	e, t := transposeCore(d, l)
	left, right := frontierSpace(d, l, limit), frontierSpace(e, t, limit)
	var after *planner
	c := newCrossing(limit)
	for mask := range dp {
		n := l.Width
		for i, a := range l.Axes {
			if mask>>i&1 != 0 {
				n = n / a.Cols * a.Rows
			}
		}
		if n > limit {
			continue
		}
		left.state(mask)
		right.frontier(full^mask, true)
		step := 1
		for i := k - 1; i >= 0; i-- {
			a := l.Axes[i]
			if mask>>i&1 == 0 {
				step *= a.Cols
				continue
			}
			if a.Rows > 2 && a.Cols == 2 {
				// The predecessor of this contraction in the
				// transposed program is the current cut.
				c.atCut(right, left, nil, i, n, step)
				dp.extend(mask^(1<<i), i, n*(2*a.Cols-1), c.prices().reversed(), goal)
			}
			step *= a.Rows
		}
		step = 1
		for i := k - 1; i >= 0; i-- {
			a := l.Axes[i]
			if mask>>i&1 != 0 {
				step *= a.Rows
				continue
			}
			groups := n / a.Cols
			if groups <= limit/a.Rows && (a.Rows == 2 || a.Cols > 2) {
				if a.Rows > 2 {
					// Only a wide-by-wide axis needs an extra
					// sweep. These axes also shrink the sum of
					// all cut volumes relative to p*q.
					if after == nil {
						after = frontierSpace(e, t, limit)
					}
					after.frontier((full^mask)^(1<<i), true)
				}
				c.atCut(left, right, after, i, n, step)
				dp.extend(mask, i, groups*a.Rows*(2*a.Cols-1), c.prices(), goal)
			}
			step *= a.Cols
		}
	}
	order, path := make([]int, k), make([]int, k+1)
	mask := full
	for i := k - 1; i >= 0; i-- {
		j := dp[mask][path[i+1]].last
		if j < 0 {
			panic("no feasible order")
		}
		order[i], path[i] = j/2, j%2
		mask ^= 1 << order[i]
	}
	return order, path, c, dp[full][0]
}
