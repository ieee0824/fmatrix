package factorgrid

import "slices"

// Does a*b divide c*d? All factors are positive, and either
// product may exceed a word. Cancel across the two products.
func dividesPair(a, b, c, d uint64) bool {
	g := gcd(a, c)
	a, c = a/g, c/g
	if d%a != 0 {
		return false
	}
	d /= a
	return d%(b/gcd(b, c)) == 0
}

// A binary axis whose cross ratio is an integer or its reciprocal
// only permutes the contexts of later stages. If there are few other
// axes, enumerate just their orders. Each remaining axis can choose
// its cheapest gap independently.
//
// (nil,true) means the natural order is optimal. false requests the
// full subset planner. No factorization of the integer entries.
func binaryOrder(d core, l Layout) ([]int, bool) {
	n, k := l.Width, len(l.Axes)
	for _, g := range l.Axes {
		if g != (Axis{2, 2}) {
			return nil, false
		}
	}
	var pivots, free []int
	for i := range k {
		t := n >> (i + 1)
		a, b, c, e := d.at(0, 0), d.at(t, t), d.at(0, t), d.at(t, 0)
		if dividesPair(a, b, c, e) || dividesPair(c, e, a, b) {
			free = append(free, i)
		} else {
			pivots = append(pivots, i)
		}
	}
	r := len(pivots)
	if r == 0 {
		return nil, true
	}
	// Cap the additional table at 2N prices and the search at
	// O(k*N*N) work. The dense core itself has N*N entries.
	if k > 2*(n>>r) {
		return nil, false
	}
	budget := n * n / (r + 1)
	for j := 2; j <= r; j++ {
		if budget < j {
			return nil, false
		}
		budget /= j
	}
	w := newPlanner(d, l, n)
	tab := make([]uint64, k*(1<<r))
	for subset := range 1 << r {
		mask := 0
		for j, a := range pivots {
			if subset&(1<<j) != 0 {
				mask |= 1 << a
			}
		}
		w.state(mask)
		for i := range k {
			if mask&(1<<i) != 0 {
				continue
			}
			u := w.catalog.classify(w.old, 2, n>>(i+1))
			_, tab[subset*k+i] = layoutCost(4, n/2, u)
		}
	}
	return insertFree(tab, k, pivots, free), true
}

// tab[mask*k+i] charges axis i after exactly that subset of
// pivots. Binary stages all have the same arithmetic and volume.
func insertFree(tab []uint64, k int, pivots, free []int) []int {
	r := len(pivots)
	path := make([]int, r)
	for i := range path {
		path[i] = i
	}
	price := make([]uint64, k)
	gap := make([]int, k)
	best := ^uint64(0)
	out := make([]int, 0, k)
	var visit func(int)
	visit = func(pos int) {
		if pos < r {
			for i := pos; i < r; i++ {
				path[pos], path[i] = path[i], path[pos]
				visit(pos + 1)
				path[pos], path[i] = path[i], path[pos]
			}
			return
		}
		mask := 0
		total := uint64(0)
		for i := 0; i <= r; i++ {
			row := tab[mask*k : (mask+1)*k]
			for _, a := range free {
				if i == 0 || row[a] < price[a] {
					price[a], gap[a] = row[a], i
				}
			}
			if i == r {
				break
			}
			b := path[i]
			total += row[pivots[b]]
			mask |= 1 << b
		}
		for _, a := range free {
			total += price[a]
		}
		if total >= best {
			return
		}
		best = total
		out = out[:0]
		for i := 0; i <= r; i++ {
			for _, a := range free {
				if gap[a] == i {
					out = append(out, a)
				}
			}
			if i < r {
				out = append(out, pivots[path[i]])
			}
		}
	}
	visit(0)
	if slices.IsSorted(out) {
		return nil
	}
	return out
}
