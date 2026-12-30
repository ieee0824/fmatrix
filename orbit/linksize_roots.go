package orbit

import "slices"

// rootBounds returns absolute lower bounds for the singleton branch
// and extra terms to add to the independent small-group edge bound.
func (s *sizeMatrix) rootBounds(drop linksProfile) ([]int, []int) {
	m, n := len(s.active), s.n
	modes := make([]sizeMode, n)
	requests := make([]sizePair, 0, n)
	two := 0
	for v := range n {
		e := s.histogram(0, v+1, 1, true)
		modes[v] = e.sizeMode
		requests = append(requests, e.omitted[:e.requests]...)
		if e.requests == 2 {
			two++
		}
	}
	// Deleting k root edges removes at most the k largest request
	// counts. The only possible counts are 0, 1, and 2.
	conflict := make([]int, n)
	unsatisfied := len(requests) - sizeCompatible(requests, m)
	for k := range conflict {
		conflict[k] = max(0, unsatisfied-k-min(k, two))
	}

	// Restore cost order (ranked is in order of savings). By Kruskal,
	// the k cheapest real MST edges give the cheapest k-edge forest.
	forest := make([]int, n)
	for k, e := range drop.ranked {
		forest[k+1] = e.cost
	}
	slices.Sort(forest[1:])
	for k := 1; k < n; k++ {
		forest[k] += forest[k-1]
	}

	// Supposing row r is the singleton, evaluate the cheapest n-k
	// root edges twice: once for excess relative to independent edge
	// prices and once for absolute price. Keep the two minima distinct.
	excess, absolute := make([]int, n), make([]int, n)
	order := make([]int, n)
	for i, row := range s.active {
		var counts [3]int
		for v, mode := range modes {
			cost := mode.without(uint64(s.a[row*n+v]))
			counts[cost-drop.roots[v+1]]++
			order[v], s.keys[v] = v, uint64(cost)
		}
		s.sort(order)
		sum := 0
		for j, v := range order {
			sum += int(s.keys[v])
			roots, k := j+1, n-1-j
			penalty := max(0, roots-counts[0]) + max(0, roots-counts[0]-counts[1])
			if i == 0 || penalty < excess[k] {
				excess[k] = penalty
			}
			if i == 0 || sum < absolute[k] {
				absolute[k] = sum
			}
		}
	}
	for k := range absolute {
		absolute[k] = max(absolute[k]+forest[k], drop.price[k]+excess[k])
	}
	return absolute, conflict
}

// With m=4 both pairs of the same matching can be satisfied. With
// m>4 distinct requests always overlap, so keep just the largest class.
func sizeCompatible(requests []sizePair, m int) int {
	if m == 4 {
		var counts [3]int
		for _, pair := range requests {
			counts[pair.color(m)]++
		}
		return max(counts[0], counts[1], counts[2])
	}
	slices.SortFunc(requests, func(x, y sizePair) int {
		if x.a != y.a {
			return x.a - y.a
		}
		return x.b - y.b
	})
	best, run := 0, 0
	for i, x := range requests {
		if i == 0 || x != requests[i-1] {
			run = 0
		}
		run++
		best = max(best, run)
	}
	return best
}
