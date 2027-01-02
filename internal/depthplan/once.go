package depthplan

import "slices"

// Once schedules full-width bands with exactly one expansion of each
// operand. It first minimizes calls and then the number of bands. It
// returns nil when the input is invalid or the budget does not suffice.
// Partial sums remain live until every band is complete. Storage for the
// right operand can grow in the first band and shrink in the last one.
func (s Shape) Once(budget int) []Turn {
	if !s.possible() || budget < 1 {
		return nil
	}
	m, k, w := s.Rows, s.Inner, int64(s.Cols)
	free := s.Words - int64(m)*w
	var solo []Turn
	if d := int(min(int64(k), free/(int64(m)+w))); d > 0 {
		if n := 1 + (k-1)/d; n <= budget {
			budget = n
			solo = []Turn{{Rows: m, Depths: equalParts(k, n)}}
		}
	}
	// In a plan with a boundary the first call of the last band
	// must have room for all of B and at least one element of A.
	if budget == 1 || m == 1 || free <= w*int64(k) {
		return solo
	}
	mid := s
	mid.Words -= w * int64(k)
	g := grid{mid, 1, 1}
	first, last := []int{0}, []int{0}
	far := []int{0}
	best := 0
	// Search only up to the first feasible call count. Using a
	// subpartition of unit-height bands needs at most m*k calls.
	budget = int(min(int64(budget), int64(m)*int64(k)))
	for c := 1; c <= budget; c++ {
		if solo != nil && c == budget {
			return solo
		}
		if c <= k {
			first = append(first, s.edgeRows(c, true))
			last = append(last, s.edgeRows(c, false))
		}
		end := first[min(c, k)]
		for z := 1; z <= min(c-1, k); z++ {
			if far[c-z] > 0 && far[c-z] >= m-last[z] && last[z] > 0 {
				best = c
				break
			}
		}
		if best != 0 {
			break
		}
		if c > 1 {
			end = max(end, extendOnce(g, far, c))
		}
		far = append(far, end)
	}
	if best == 0 {
		return nil
	}

	// Recover the minimum number of bands at the minimum call count.
	// Every prefix here keeps the entire right operand on exit.
	prev := make([]int, best)
	for c := 1; c < best; c++ {
		prev[c] = first[min(c, k)]
	}
	reach := [][]int{prev}
	for len(reach) < m {
		for z := 1; z <= min(best-1, k); z++ {
			if prev[best-z] == 0 || last[z] == 0 || prev[best-z] < m-last[z] {
				continue
			}
			return s.restoreOnce(g, reach, best-z, z)
		}
		next := make([]int, best)
		for c := 1; c < best; c++ {
			next[c] = max(prev[c], extendOnce(g, prev, c))
		}
		reach = append(reach, next)
		prev = next
	}
	panic("single expansion traceback")
}

// g.Words already excludes all of B. A new row needs p words of A
// and w output words. Charging p*w here again would count B twice.
func middleReach(g grid, done, p int) int {
	free := g.Words - int64(done)*int64(g.Cols)
	if free <= 0 {
		return done
	}
	return done + int(min(int64(g.Rows-done), free/(int64(p)+int64(g.Cols))))
}

// Every additional middle band has to retain all of B throughout.
// With the number of calls fixed, minimizing the largest depth is optimal.
// Equal maximum depths are grouped because prev is nondecreasing.
func extendOnce(g grid, prev []int, c int) int {
	end := 0
	for j := 1; j <= min(c-1, g.Inner); {
		p := 1 + (g.Inner-1)/j
		if prev[c-j] > 0 {
			end = max(end, middleReach(g, prev[c-j], p))
		}
		if p == 1 {
			break
		}
		j = 1 + (g.Inner-1)/(p-1)
	}
	return end
}

// For a last band read the eviction schedule backwards. It becomes a
// growing prefix of B exactly like the first band. The only difference
// is how many partial sums are already live. Binary search on height.
func (s Shape) edgeRows(n int, first bool) int {
	lo, hi := 0, s.Rows-1
	for lo < hi {
		rows := lo + 1 + (hi-lo-1)/2
		if s.edgeFits(rows, n, first, nil) {
			lo = rows
		} else {
			hi = rows - 1
		}
	}
	return lo
}
func (s Shape) edgeFits(rows, n int, first bool, dst []int) bool {
	done := s.Rows
	if first {
		done = rows
	}
	x := cacheBand{s.Inner, rows, s.Cols, n, s.Words - int64(done)*int64(s.Cols)}
	return x.fill(0, s.Inner, 1, dst)
}

func (s Shape) restoreOnce(g grid, reach [][]int, c, last int) []Turn {
	k := s.Inner
	out := make([]Turn, len(reach)+1)
	end := reach[len(reach)-1][c]
	out[len(reach)] = Turn{Rows: s.Rows - end, In: k, Depths: make([]int, last)}
	if !s.edgeFits(s.Rows-end, last, false, out[len(reach)].Depths) {
		panic("last band")
	}
	slices.Reverse(out[len(reach)].Depths)
	for i := len(reach) - 1; i > 0; i-- {
		prev := reach[i-1]
		found := false
		for n := 1; n <= min(c-1, k); n++ {
			start := prev[c-n]
			if start == 0 || start >= end || middleReach(g, start, 1+(k-1)/n) < end {
				continue
			}
			out[i] = Turn{Rows: end - start, In: k, Out: k, Depths: equalParts(k, n)}
			c, end = c-n, start
			found = true
			break
		}
		if !found {
			panic("middle band")
		}
	}
	out[0] = Turn{Rows: end, Out: k, Depths: make([]int, c)}
	if !s.edgeFits(end, c, true, out[0].Depths) {
		panic("first band")
	}
	return out
}

func equalParts(k, n int) []int {
	ds := make([]int, n)
	for i := range n {
		ds[i] = 1 + (k-1)/(n-i)
		k -= ds[i]
	}
	return ds
}
