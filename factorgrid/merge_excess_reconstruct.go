package factorgrid

// A previously dominated guard may matter after a paid cut.
func localExcessGuards(dst, all []pairGuard, l, h int) []pairGuard {
	dst = dst[:0]
	for _, v := range all {
		if l < v.first && v.last < h {
			dst = append(dst, pairGuard{v.lo - l, v.hi - l, v.first - l, v.last - l})
		}
	}
	return dst
}

// Clear free roots before using paid witnesses. At most B paid cuts
// and 2B+1 decompositions for a successful plan at budget B.
func (a excessFront) reconstruct(guards []pairGuard) (priority []int, paid int) {
	priority = make([]int, a.d)
	if a.d < 2 {
		return priority, 0
	}
	if a.budget(0, a.d) == a.K {
		panic("unaffordable interval")
	}
	stack := [][2]int{{0, a.d}}
	var local []pairGuard
	seen := 0
	for len(stack) > 0 {
		item := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		l, h := item[0], item[1]
		local = localExcessGuards(local, guards, l, h)
		cuts, n := waveBoundaries(h-l, local)
		for j := 1; j < h-l; j++ {
			if cuts[j] != 1 {
				priority[l+j] = cuts[j] - seen
			}
		}
		seen += n
		for x := l; x < h; {
			y := x + 1
			for y < h && cuts[y-l] == 1 {
				y++
			}
			if y > x+1 {
				b := a.budget(x, y)
				if b < 1 || b >= a.K {
					panic("unreachable core")
				}
				k := a.first[x*a.K+b]
				if k <= x || k >= y {
					panic("invalid paid witness")
				}
				priority[k] = -seen
				seen++
				paid++
				if x+1 < k {
					stack = append(stack, [2]int{x, k})
				}
				if k+1 < y {
					stack = append(stack, [2]int{k, y})
				}
			}
			x = y
		}
	}
	if seen != a.d-1 || paid > a.budget(0, a.d) {
		panic("incomplete frontier tree")
	}
	return priority, paid
}
