package orbit

// groupTwo considers all signed trees on the two nonzero column types,
// including the star. A copy of a nonzero type costs one more addition.
// Return a lower bound across all trees and a partition for the cheapest
// of the feasible constructions. groupMatching supplies a 7/6 guarantee.
func (w *compiler) groupTwo(tree []groupEdge, types []int, count, copies int) (int, []int, int) {
	u, v := 0, 0
	for _, e := range tree {
		if e.cost >= 2 {
			u, v = v, e.v
		}
	}
	rows, freq := make([]int, count), make([]int, count)
	for i, t := range types {
		rows[t] = i * w.n
		freq[t]++
	}
	lower, upper := 2*w.m*w.n+w.n+1, 2*w.m*w.n+w.n+1
	var best []int
	groups := 0
	visit := func(a, b int, s int64) {
		// s == 0 encodes the star, otherwise the tree is 0-a-b.
		x := w.groupCoordinates(rows, a, 0, 0)
		y := w.groupCoordinates(rows, b, a, s)
		lo, hi, assignment, g := groupMatching(x, y, freq)
		extra := copies
		if s != 0 {
			extra++
		}
		lower = min(lower, 2*lo+extra)
		if price := 2*hi + extra; price < upper {
			upper, best, groups = price, assignment, g
		}
	}
	visit(u, v, 0)
	visit(u, v, 1)
	visit(v, u, 1)
	if !w.opt.NoSigns {
		visit(u, v, -1)
		visit(v, u, -1)
	}
	labels := make([]int, w.m)
	for i, t := range types {
		labels[i] = best[t]
	}
	return lower, labels, groups
}

// Densely number the nonzero values of column v minus s times column u.
// A zero is represented by number 0, even when no row has that value.
func (w *compiler) groupCoordinates(rows []int, v, u int, s int64) []int {
	ids := w.modeIDs[:len(rows)]
	for i, base := range rows {
		ids[i] = i
		w.keys[i] = uint64(w.at(base, v) - s*w.at(base, u))
	}
	w.sort(ids)
	out := make([]int, len(rows))
	var last uint64
	id := 0
	for _, i := range ids {
		if z := w.keys[i]; z != last {
			id++
			last = z
		}
		out[i] = id
	}
	return out
}

// Each distinct row type (x,y) has multiplicity freq. Repeated types
// and types supported on at most one coordinate can have their own
// centers in an optimum. The remaining types are edges of a simple
// bipartite graph. Use a maximal matching on the edges not incident
// to any forced center. Owners are one-based, output labels zero-based.
func groupMatching(x, y, freq []int) (lower, upper int, labels []int, groups int) {
	left := make([]int, len(x)+1)
	right := make([]int, len(y)+1)
	labels = make([]int, len(x))
	base := 0
	for i, f := range freq {
		if f == 1 && x[i] != 0 && y[i] != 0 {
			base++
			continue
		}
		labels[i] = groups
		groups++
		if x[i] != 0 {
			left[x[i]] = groups
			base++
		}
		if y[i] != 0 {
			right[y[i]] = groups
			base++
		}
	}
	// Delete edges already covered by the forced centers. Degrees
	// and leaf neighbors below refer only to this remaining graph.
	active := make([]int, 0, len(freq))
	dx, dy := make([]int, len(left)), make([]int, len(right))
	for i, f := range freq {
		if f != 1 || x[i] == 0 || y[i] == 0 {
			continue
		}
		u, v := left[x[i]], right[y[i]]
		if u != 0 || v != 0 {
			labels[i] = max(u, v) - 1
			continue
		}
		active = append(active, i)
		dx[x[i]]++
		dy[y[i]]++
	}
	leafX, leafY := make([]bool, len(left)), make([]bool, len(right))
	for _, i := range active {
		if dy[y[i]] == 1 {
			leafX[x[i]] = true
		}
		if dx[x[i]] == 1 {
			leafY[y[i]] = true
		}
	}
	matching := 0
	for pass := 0; pass < 2; pass++ {
		for _, i := range active {
			a, b := x[i], y[i]
			first := dx[a] >= 2 && dy[b] >= 2 && (leafX[a] || leafY[b])
			if first != (pass == 0) {
				continue
			}
			if owner := max(left[a], right[b]); owner > 0 {
				labels[i] = owner - 1
				continue
			}
			labels[i] = groups
			groups++
			matching++
			left[a], right[b] = groups, groups
		}
	}
	edges := len(active)
	lower = base + max((matching+1)/2, 2*matching-edges, (6*matching-edges+6)/7)
	upper = base + matching
	return
}
