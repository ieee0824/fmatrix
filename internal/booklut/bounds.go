package booklut

// A scalar shortest path supplies either the exact constrained optimum or
// an upper bound on each suffix. All prices are integers. The multiplier
// is a nonnegative fraction, so no rounding is required.
type point struct {
	price uint64
	roots int
}

type weight struct {
	den, num uint64
}

func (w weight) cost(p uint64, r int) uint64 {
	return w.den*p + w.num*uint64(r)
}

type path struct {
	point
	width byte
}

type restriction struct {
	weight
	usable  [cols]byte
	ceiling [cols]uint64
}

func (w *Workspace) shortest(lambda weight, limit int, dst *[cols + 1]path) {
	w.stats.Passes++
	dst[cols] = path{}
	for i := cols - 1; i >= 0; i-- {
		best := ^uint64(0)
		for size := 1; size <= min(width, cols-i); size++ {
			edge := &w.win[i].part[size]
			if int(edge.roots) > limit {
				break
			}
			if edge.dominated {
				continue
			}
			w.stats.Scalar++
			s := &dst[i+size]
			price, n := s.price+edge.price(), s.roots+int(edge.roots)
			cost := lambda.cost(price, n)
			// Ties prefer fewer roots, then the first cut. This is also
			// the order of the original Pareto frontier's best solution.
			if cost < best || cost == best && n < dst[i].roots {
				best = cost
				dst[i] = path{point{price, n}, byte(size)}
			}
		}
	}
}

func (w *Workspace) use(path *[cols + 1]path) {
	clear(w.choice[0][:])
	for i := 0; i < cols; {
		x := path[i]
		w.choice[i][x.roots] = x.width
		i += int(x.width)
	}
}

// The unrestricted optimum is shared between the two capacities. When
// necessary intersect the lines of a feasible and an over-budget path.
// Any multiplier is safe: the pass limit affects pruning only.
func (w *Workspace) selectPath(limit int, initial *[cols + 1]path) {
	if initial[0].roots <= limit {
		w.stats.Unconstrained++
		w.use(initial)
		return
	}
	high := initial[0].point
	var low point
	for i := range cols {
		single := &w.win[i].part[1]
		low.price += single.price()
		low.roots += int(single.roots)
	}
	incumbent := low.price
	var suffix [cols + 1]path
	var rule restriction
	for pass := 0; pass < 12; pass++ {
		// high and low minimize at different slopes, except the feasible
		// seed, which is just the singleton partition.
		rule.weight = weight{uint64(high.roots - low.roots), low.price - high.price}
		w.shortest(rule.weight, limit, &suffix)
		p := suffix[0].point
		if p.roots == limit {
			w.stats.Exact++
			w.use(&suffix)
			return
		}
		if p.roots < limit {
			incumbent = min(incumbent, p.price)
		}
		if rule.cost(p.price, p.roots) == rule.cost(low.price, low.roots) {
			break
		}
		if p.roots < limit {
			low = p
		} else {
			high = p
		}
	}
	w.stats.Restricted++
	// Keep an edge only when some prefix and some suffix can still meet
	// the incumbent. These paths may ignore capacity, so they are lower
	// bounds. Retaining equality preserves every tie of the original DP.
	ceiling := rule.cost(incumbent, limit)
	var pre [cols + 1]uint64
	for i := 1; i <= cols; i++ {
		pre[i] = ^uint64(0)
	}
	for i := range cols {
		if pre[i] > ceiling {
			continue
		}
		rule.ceiling[i] = ceiling - pre[i]
		for size := 1; size <= min(width, cols-i); size++ {
			edge := &w.win[i].part[size]
			if int(edge.roots) > limit {
				break
			}
			if edge.dominated {
				continue
			}
			j := i + size
			cost := pre[i] + rule.cost(edge.price(), int(edge.roots))
			if cost+rule.cost(suffix[j].price, suffix[j].roots) > ceiling {
				continue
			}
			rule.usable[i] |= 1 << (size - 1)
			pre[j] = min(pre[j], cost)
		}
	}
	w.partition(limit, &rule)
}
