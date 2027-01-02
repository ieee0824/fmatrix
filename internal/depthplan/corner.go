package depthplan

// Corner uses only two directions. Finish a prefix in row strips,
// retaining all prefix terms from the start. For the remaining terms
// update all rows at once. Find the fewest calls in this smaller family
// in O(budget^2) time with constant extra storage besides the result.
// The time bound does not depend separately on the inner dimension.
func (s Shape) Corner(budget int) []Visit {
	if !s.possible() || budget < 1 {
		return nil
	}
	m, k, w := s.Rows, s.Inner, int64(s.Cols)
	free := s.Words - int64(m)*w
	p := int(min(int64(k), free/(int64(m)+w)))
	tails := 0
	best := pathCut{}
	if p > 0 {
		whole := 1 + (k-1)/p
		if whole <= budget {
			best.tail = whole
			budget = whole - 1
		}
		tails = min(budget, whole-1)
	}
	// With a prefix of length e the next strip may use at most h
	// rows, (e+w)h <= F-w(x+e). The endpoint x+h is nondecreasing
	// in the previous endpoint x, so greedily maximize each h.
	height := func(e, x int) int {
		end := s.Words - w*(int64(x)+int64(e))
		return int(min(int64(m-x), end/(int64(e)+w)))
	}
	for t := tails; t >= 0; t-- {
		e := k - t*p
		if int64(e)*w >= free {
			break
		}
		x, j := 0, 0
		for x < m && j < budget-t {
			h := height(e, x)
			if h == 0 {
				break
			}
			x += h
			j++
		}
		if x == m {
			best = pathCut{e: e, tail: t, grow: j}
			budget = t + j - 1
		}
	}
	if best.tail+best.grow == 0 {
		return nil
	}
	out := make([]Visit, 0, best.grow+best.tail)
	for x := 0; x < m && best.e > 0; {
		h := height(best.e, x)
		x += h
		out = append(out, Visit{m - x, h, 0, best.e, 0, best.e, false})
	}
	return s.finishPath(out, best.e, best.tail)
}
