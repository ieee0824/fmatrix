package depthplan

import "slices"

// Visit describes a full-width call. Apply A[Begin:Begin+Rows,At:At+Depth]
// to B[At:At+Depth,:]. Add to initialized output if Add, otherwise set it.
// Expanded B[Lo:Hi,:] is resident, in order, starting at workspace offset
// zero. Output rows are initialized from high addresses towards low ones.
type Visit struct {
	Begin, Rows, At, Depth int
	Lo, Hi                 int
	Add                    bool
}

// Frontier finds a fewest-call schedule among the following paths.
// Grow a rectangle of finished (row,depth) pairs by one strip per call.
// Split the rectangle still missing by choosing a row strip to do first
// or a depth strip to do last. Finish any remaining depths across all
// rows, one call per strip. A and B are read once, with no relocation.
// See docs/ONE_FRONTIER.md for the exact scope of the minimum.
//
// Space is O(C*L), time O(C*C*L) for budget C and L the largest
// possible resident prefix (at most Inner). Returns nil if infeasible.
func (s Shape) Frontier(budget int) []Visit {
	if !s.possible() || budget < 1 {
		return nil
	}
	m, w, k := s.Rows, int64(s.Cols), s.Inner
	free := s.Words - int64(m)*w
	p := int(min(int64(k), free/(int64(m)+w)))
	best := pathCut{}
	tails := 0
	if p > 0 {
		whole := 1 + (k-1)/p
		if whole <= budget {
			best.tail = whole
			budget = whole - 1
		}
		tails = min(budget, whole-1)
	}
	limit := int(min(int64(k), (free-1)/w))
	if budget > 0 && limit >= k-tails*p {
		// Fill the table of rectangles once. Limit the search by
		// the known cost of the best feasible suffix-only plan.
		grow := boundary{m, w, s.Words, false}
		up := [][]int{grow.base(limit)}
		for t := tails; t >= 0; t-- {
			e := k - t*p
			if e > limit {
				break
			}
			if t >= budget {
				continue
			}
			for len(up) <= budget-t && up[len(up)-1][limit] < m {
				up = append(up, grow.advance(up[len(up)-1], make([]int, limit+1)))
			}
			// At fixed t only the shortest possible prefix e
			// needs testing. Sweep all allocations between phases.
			close := boundary{m, w, free - int64(e)*w, true}
			row, next := close.base(e), make([]int, e+1)
			c := min(budget-t, len(up)-1)
			for j := 0; t+j <= budget; j++ {
				c = min(c, budget-t-j)
				for c > 0 && up[c-1][e] >= m-row[e] {
					c--
				}
				if up[c][e] >= m-row[e] {
					best = pathCut{e, t, c, j}
					budget = t + c + j - 1
				}
				if t+j >= budget {
					break
				}
				row, next = close.advance(row, next), row
			}
		}
		if best.e != 0 {
			return s.tracePath(best, up)
		}
	}
	if best.tail == 0 {
		return nil
	}
	return s.finishPath(nil, 0, best.tail)
}

type pathCut struct {
	e, tail, grow, close int
}

// At fixed depth y, the boundary gives the largest height x achievable
// with at most c strips. For growth, space=F. For the final rectangle
// (closing), space=F-w*(M+E) is the slack when all rows and E depths
// have been touched.
type boundary struct {
	m        int
	w, space int64
	closing  bool
}

func (g boundary) base(e int) []int {
	a := make([]int, e+1)
	a[0] = g.m
	return a
}

// A row strip from height u to x can use (x-u)*y words of A.
// Growth must also pay w*(x+y). Closing has an extra w*u available.
// Use differences so that all intermediate values fit in int64.
func (g boundary) horizontal(u, y int) int {
	a, b := int64(u), int64(y)
	if g.closing {
		return u + int(min(int64(g.m-u), (g.space+g.w*a)/b))
	}
	return u + int(min(int64(g.m-u), (g.space-g.w*(a+b))/(b+g.w)))
}

// A depth strip from r to y can use x*(y-r) words of A.
func (g boundary) vertical(r, y int) int {
	a, b := int64(r), int64(y)
	if g.closing {
		return int(min(int64(g.m), (g.space+g.w*a)/(b-a)))
	}
	return int(min(int64(g.m), (g.space-g.w*b)/(g.w+b-a)))
}

func (g boundary) advance(prev, line []int) []int {
	line[0] = g.m
	r := 0
	for y := 1; y < len(prev); y++ {
		x := g.horizontal(prev[y], y)
		// Maximize min(prev[r], vertical(r,y)) for 0 <= r < y.
		// The first term decreases, the second increases. The
		// crossing can only move to the right as y increases.
		for r < y && prev[r] > g.vertical(r, y) {
			r++
		}
		if r > 0 {
			x = max(x, g.vertical(r-1, y))
		}
		if r < y {
			x = max(x, prev[r])
		}
		line[y] = x
	}
	return line
}

// Remove the largest possible strip in a direction. A smaller
// predecessor in either coordinate never costs more calls.
func (g boundary) remove(x, y int, prev []int) (int, int) {
	a, b := int64(x), int64(y)
	room := g.space - g.w*(a+b)
	h, d := room/b, room/a
	if g.closing {
		h = (g.space + g.w*a) / (b + g.w)
		d = (g.space + g.w*b) / (a + g.w)
	}
	u := x - int(min(a, h))
	if h > 0 && prev[y] >= u {
		return u, y
	}
	r := y - int(min(b, d))
	if d <= 0 || prev[r] < x {
		panic("frontier predecessor")
	}
	return x, r
}

func (s Shape) tracePath(z pathCut, up [][]int) []Visit {
	e, m, w := z.e, s.Rows, int64(s.Cols)
	high := up[z.grow][e]
	grow := boundary{m, w, s.Words, false}
	out := make([]Visit, z.grow, z.grow+z.close+z.tail)
	x, y := high, e
	for j := z.grow - 1; j >= 0; j-- {
		u, r := grow.remove(x, y, up[j])
		if u != x {
			out[j] = Visit{m - x, x - u, 0, y, 0, y, false}
		} else {
			out[j] = Visit{m - x, x, r, y - r, 0, y, r != 0}
		}
		x, y = u, r
	}
	if x != 0 && y != 0 {
		panic("frontier prefix")
	}

	// Carve a row strip off the front, or defer a depth strip
	// to the end. Deferred calls run in reverse order and discard
	// B from the high end. The innermost strip initializes the
	// last untouched rows if no horizontal strip reached them.
	close := boundary{m, w, s.Words - w*(int64(m)+int64(e)), true}
	down := [][]int{close.base(e)}
	for len(down) < z.close {
		down = append(down, close.advance(down[len(down)-1], make([]int, e+1)))
	}
	var last []Visit
	a, b := m-high, e
	for j := z.close - 1; j >= 0; j-- {
		u, r := close.remove(a, b, down[j])
		if u != a {
			out = append(out, Visit{u, a - u, e - b, b, 0, e, false})
		} else {
			last = append(last, Visit{0, a, e - b, b - r, 0, e - r, r != 0})
		}
		a, b = u, r
	}
	if a != 0 && b != 0 {
		panic("frontier suffix")
	}
	slices.Reverse(last)
	return s.finishPath(append(out, last...), e, z.tail)
}

func (s Shape) finishPath(out []Visit, e, calls int) []Visit {
	for j := calls; j > 0; j-- {
		d := 1 + (s.Inner-e-1)/j
		out = append(out, Visit{0, s.Rows, e, d, e, e + d, e != 0})
		e += d
	}
	return out
}
