// Package rankpack explores exact disjoint packing with a separate upper
// bound for each rank. It is independent of the matrix encoding.
package rankpack

// Pack returns a maximum packing in decreasing order of the first index.
// Row a gives the inclusive maximum index of each successor of a, in
// increasing rank order. Empty rows specify singletons. As a increases,
// row length cannot increase and a retained deadline cannot decrease.
// Endpoints may precede a (making the group impossible).
func Pack(deadlines [][]int) [][]int {
	n := len(deadlines)
	for a, row := range deadlines {
		if a > 0 && len(row) > len(deadlines[a-1]) {
			panic("rankpack: increasing group size")
		}
		for j, d := range row {
			if d < 0 || d >= n || j > 0 && d < row[j-1] || a > 0 && d < deadlines[a-1][j] {
				panic("rankpack: invalid deadline")
			}
		}
	}
	// pred[i+1] is the predecessor of i, including i if still available.
	// A rejected leader remains available as a successor for earlier groups.
	pred := make([]int, n+1)
	for i := range pred {
		pred[i] = i
	}
	find := func(i int) int {
		for pred[i] != i {
			pred[i] = pred[pred[i]]
			i = pred[i]
		}
		return i
	}
	var out [][]int
	var selected []int
	for a := n - 1; a >= 0; a-- {
		row := deadlines[a]
		if len(row) >= n-a || len(row) > 0 && row[0] <= a {
			continue
		}
		selected = selected[:0]
		next := n
		for j := len(row) - 1; j >= 0; j-- {
			next = find(min(next, row[j]+1)) - 1
			if next <= a {
				break
			}
			selected = append(selected, next)
		}
		if len(selected) == len(row) {
			group := make([]int, len(row)+1)
			group[0] = a
			for i, point := range selected {
				group[len(row)-i] = point
			}
			for _, point := range group {
				pred[point+1] = find(point)
			}
			out = append(out, group)
		}
	}
	return out
}

// PackDistances takes strictly increasing positions, and nondecreasing
// inclusive distance limits from the leader to each of its successors.
// The returned groups contain indices, just like Pack. It does not form
// the matrix of deadlines or an array indexed by the largest position.
func PackDistances(points, limits []uint32) [][]int {
	for i := 1; i < len(points); i++ {
		if points[i-1] >= points[i] {
			panic("rankpack: positions must strictly increase")
		}
	}
	for j := 1; j < len(limits); j++ {
		if limits[j-1] > limits[j] {
			panic("rankpack: decreasing distance limit")
		}
	}
	k := 1 + len(limits)
	if k > len(points) {
		return nil
	}
	var out [][]int
	var live []int // unmatched successors in decreasing order
	chosen := make([]int, len(limits))
	for a := len(points) - 1; a >= 0; a-- {
		if k == 1 {
			out = append(out, []int{a})
			continue
		}
		drop := 0
		for drop < len(live) && points[live[drop]]-points[a] > limits[k-2] {
			drop++
		}
		if drop != 0 {
			live = live[:copy(live, live[drop:])]
		}
		i, j := 0, k-2
		for j >= 0 && i < len(live) {
			if points[live[i]]-points[a] <= limits[j] {
				chosen[j] = live[i]
				j--
			}
			i++
		}
		if j >= 0 {
			live = append(live, a)
			continue
		}
		group := make([]int, k)
		group[0] = a
		copy(group[1:], chosen)
		out = append(out, group)
		kept := live[:0]
		j = k - 2
		for _, p := range live {
			if j >= 0 && p == chosen[j] {
				j--
			} else {
				kept = append(kept, p)
			}
		}
		live = kept
	}
	return out
}
