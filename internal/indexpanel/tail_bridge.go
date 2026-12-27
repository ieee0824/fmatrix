//go:build !armprobe || tailprobe

package indexpanel

// All paths in one of these graphs contain the same middle edge.
// Its lower endpoint is an exact product, the upper endpoint may be
// nominal, and each subsequent digit can end at a truncated stripe.
type tailGraph struct {
	radixGraph
	bridge   tailBridge
	mid      int
	low, bin []uint16
	prefix   []radixBill
	path     [16]int
}

func tailSlice[T any](p []T, n int) []T {
	if n > cap(p) {
		return make([]T, n, n+n/2)
	}
	return p[:n]
}

func (g *tailGraph) prepare(m, k, price int, e tailBridge) {
	g.m, g.k, g.price, g.bridge = m, k, price, e
	g.nodes = g.nodes[:0]
	g.edges = g.edges[:0]
	for i := 1; i <= e.u; i++ {
		if e.u%i == 0 {
			g.nodes = append(g.nodes, radixNode{at: i})
		}
	}
	g.mid = len(g.nodes) - 1
	for i := e.v; i < m; i += e.v {
		g.nodes = append(g.nodes, radixNode{at: i})
	}
	last := len(g.nodes)
	g.nodes = append(g.nodes, radixNode{at: m})
	for i := 0; i < last; i++ {
		u := &g.nodes[i]
		u.start = len(g.edges)
		if i < g.mid {
			for j := i + 1; j <= g.mid; j++ {
				v := g.nodes[j].at
				if v%u.at == 0 {
					g.edges = append(g.edges, radixEdge{to: j, width: v / u.at})
				}
			}
		} else if i == g.mid {
			g.edges = append(g.edges, radixEdge{to: i + 1, width: e.r})
		} else {
			h := i - g.mid
			for j := i + h; j < last; j += h {
				g.edges = append(g.edges, radixEdge{to: j, width: (j - g.mid) / h})
			}
			g.edges = append(g.edges, radixEdge{to: last, width: (m + u.at - 1) / u.at})
		}
		u.stop = len(g.edges)
	}
	g.votes = tailSlice(g.votes, k*len(g.edges))
	g.tail = tailSlice(g.tail, k*len(g.nodes))
	g.low = tailSlice(g.low, e.u)
	g.bin = tailSlice(g.bin, max(e.r, e.u, (m+e.v-1)/e.v))
	g.prefix = tailSlice(g.prefix, 17*k)
}

func tailHeight(m, step, r, i int) int {
	v := step * r
	return m/v*step + min(step, max(0, m%v-i*step))
}

// Counts are for the rarer bit, so undo inversion only after the vote.
// The final period can be incomplete for any digit, including low ones.
func tailTally(count []uint16, m, step int) raggedTally {
	n := len(count)
	v := n * step
	full, extra := m/v*step, m%v
	var t raggedTally
	for _, z := range count {
		t.add(int(z), full+min(step, max(0, extra)))
		extra -= step
	}
	return t
}

func (g *tailGraph) priceColumn(t *raggedBuilder, j int) radixBill {
	e := g.bridge
	w := t.ones[j]
	invert := 2*w > g.m
	best := radixBill{priceOfConstant(w, g.m, g.price), min(w, g.m-w)}
	g.cap[j] = best
	g.tail[(len(g.nodes)-1)*g.k+j] = best
	save := func(id, step int, counts []uint16) {
		v := tailTally(counts, g.m, step).fit(g.price, invert, false)
		g.votes[id*g.k+j] = radixVote{uint16(v.score - g.price*v.errors), uint16(v.errors)}
		best = cheaperBill(best, radixBill{v.score, v.errors})
	}
	// For v>=m the central digit is the outer histogram of width u.
	// Otherwise derive both this digit and all lower residues from
	// just the one histogram of width v. The upper bins keep real counts.
	b := e.v
	if b >= g.m {
		b = e.u
	}
	hi, lo := t.hist(j, (g.m+b-1)/b, b, ^uint32(0)/uint32(b)+1)
	mid := g.nodes[g.mid].start
	if e.v >= g.m {
		save(mid, e.u, hi)
	} else {
		if e.u == 1 {
			save(mid, 1, lo)
		} else {
			low := g.low[:e.u]
			clear(low)
			for z := range e.r {
				n := uint16(0)
				for i, c := range lo[z*e.u : (z+1)*e.u] {
					low[i] += c
					n += c
				}
				g.bin[z] = n
			}
			save(mid, e.u, g.bin[:e.r])
			lo = low
		}
		for i := g.mid + 1; i < len(g.nodes)-1; i++ {
			node := g.nodes[i]
			step := i - g.mid
			for id := node.start; id < node.stop; id++ {
				r := g.edges[id].width
				bin := g.bin[:r]
				clear(bin)
				z := 0
				for first := 0; first < len(hi); first += step {
					for _, c := range hi[first:min(first+step, len(hi))] {
						bin[z] += c
					}
					z++
					if z == r {
						z = 0
					}
				}
				save(id, node.at, bin)
			}
		}
	}
	for _, node := range g.nodes[:g.mid] {
		step := node.at
		for id := node.start; id < node.stop; id++ {
			r := g.edges[id].width
			bin := g.bin[:r]
			clear(bin)
			for first := 0; first < e.u; first += step * r {
				for z := range bin {
					at := first + z*step
					for _, c := range lo[at : at+step] {
						bin[z] += c
					}
				}
			}
			save(id, step, bin)
		}
	}
	return best
}

func (g *tailGraph) prices(t *raggedBuilder, fixed int, best axisChoice) bool {
	lower := axisChoice{score: fixed, q: g.bridge.q}
	for j := range g.k {
		v := g.priceColumn(t, j)
		lower.score += v.units
		lower.errors += v.errors
		if !lower.better(best) {
			return false
		}
	}
	return true
}

// The existing second-cheapest cap is valid on this DAG: at most one
// discount per column can occur on any path. Split and scratch are
// already fixed. Do not use the full-product split cost m/q here.
func (g *tailGraph) solveBridge(best tailChoice, work int) tailChoice {
	base := g.bounds().extra(work)
	for j := range g.k {
		g.prefix[j] = radixInfinity
	}
	g.visitBridge(0, 0, base, &best)
	return best
}

func (g *tailGraph) visitBridge(i, depth int, paid radixBill, best *tailChoice) {
	node := g.nodes[i]
	pref := g.prefix[depth*g.k : (depth+1)*g.k]
	floor := paid.add(node.finish)
	for j, b := range pref {
		v := cheaperBill(b, g.tail[i*g.k+j])
		if c := g.cap[j]; c.less(v) {
			floor = floor.add(v.sub(c))
		}
	}
	z := axisChoice{score: floor.units, errors: floor.errors, q: g.bridge.q}
	if !z.better(best.axisChoice) {
		return
	}
	if i == len(g.nodes)-1 {
		*best = tailChoice{axisChoice: z, n: depth, widths: g.path}
		return
	}
	for h := node.start - 1; h < node.stop; h++ {
		id := h
		if id == node.start-1 {
			id = node.unbroken
		} else if id == node.unbroken {
			continue
		}
		e := g.edges[id]
		child := g.prefix[(depth+1)*g.k : (depth+2)*g.k]
		for j, b := range pref {
			child[j] = cheaperBill(b, g.votes[id*g.k+j].bill(g.price))
		}
		g.path[depth] = e.width
		g.visitBridge(e.to, depth+1, paid.add(e.charge), best)
	}
}
