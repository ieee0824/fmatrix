package factorgrid

// Solve nearly equal consecutive blocks of width <= b+1 exactly.
// The table already contains everything through b. At b+1 it lacks
// only the two end cuts with a length-b child. Their clipped prices
// are exact. Build the upper tree over blocks by balanced bisection.
func (a bandLocal) blocks(price func(l, k, h int) (int, int)) []int {
	n := (a.d + a.b) / (a.b + 1)
	order := make([]int, a.d)
	next := 2 - a.d
	emit := func(k int) { order[k] = next; next++ }
	var solve func(int, int)
	solve = func(l, h int) {
		if l+1 >= h {
			return
		}
		var best bandCell
		if h-l <= a.stride {
			best = *a.cell(l, h)
		}
		if h-l == a.b+1 {
			for _, k := range [2]int{l + 1, h - 1} {
				g, _ := price(l, k, h)
				v := a.cell(l, k).value + a.cell(k, h).value + g
				if best.cut == 0 || v < best.value {
					best = bandCell{v, k}
				}
			}
		}
		solve(l, best.cut)
		solve(best.cut, h)
		emit(best.cut)
	}
	// Avoid i*d on 32-bit targets.
	at := func(i int) int { return i*(a.d/n) + min(i, a.d%n) }
	var join func(int, int)
	join = func(i, j int) {
		if j-i == 1 {
			solve(at(i), at(j))
			return
		}
		k := i + (j-i)/2
		join(i, k)
		join(k, j)
		emit(at(k))
	}
	join(0, n)
	return order
}
