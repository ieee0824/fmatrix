package levels

import "math/bits"

// Nested solves arbitrary root diameters when the nonroots are
// independent. N1 constrains consecutive sets. Sharing a nonroot
// constrains sets two layers apart. Keep one ternary state per pair
// U subset V, encoded by one digit each for outside V, V-U, and U.
func (g *Graph) Nested(limit int) (Result, error) {
	r := len(g.dist)
	count, err := stateCount(3, r, limit)
	if err != nil {
		return Result{}, err
	}
	size := 1 << r
	full := size - 1
	neigh, shared := make([]int, r), make([]int, r)
	classes := make([]int, size)
	for i, row := range g.adj {
		mask := 0
		for _, j := range row {
			if j < r {
				mask |= 1 << j
			} else if i >= r {
				return Result{}, ErrBlueEdge
			}
		}
		if i < r {
			neigh[i] = mask
			continue
		}
		classes[mask]++
		for a := mask; a != 0; a &= a - 1 {
			shared[bits.TrailingZeros(uint(a))] |= mask
		}
	}
	cumulative(classes, 2)
	offset := make([]int, size)
	one, two := make([]int, size), make([]int, size)
	for a := 1; a < size; a++ {
		j := bits.TrailingZeros(uint(a))
		rest := a & (a - 1)
		offset[a] = 3*offset[a>>1] + (a & 1)
		one[a] = one[rest] | neigh[j]
		two[a] = two[rest] | shared[j]
	}
	best, prev := make([]int, count), make([]int, count)
	for i := range best {
		best[i] = -1
	}
	addr := func(v, u int) int { return offset[v] + offset[u] }
	// queue[z] supplies an optimal predecessor W containing V and z.
	// Reuse its storage for each V and only visit subsets of not V.
	queue := make([]int, size)
	for v := full; v >= 0; v-- {
		other := full ^ v
		prefer := func(a, b int) int {
			if a < 0 || b >= 0 && best[addr(b, v)] > best[addr(a, v)] {
				return b
			}
			return a
		}
		for x := other; ; x = (x - 1) & other {
			w := v | x
			queue[x] = -1
			if x != 0 && best[addr(w, v)] >= 0 {
				queue[x] = w
			}
			if x == 0 {
				break
			}
		}
		for t := other; t != 0; t &= t - 1 {
			bit := t & -t
			rest := other ^ bit
			for x := rest; ; x = (x - 1) & rest {
				queue[x] = prefer(queue[x], queue[x|bit])
				if x == 0 {
					break
				}
			}
		}
		// The first submask is V. F(V,V) only depends on proper
		// supersets of V. It can subsequently precede F(V,U) for U<V.
		for u := v; ; u = (u - 1) & v {
			id := addr(v, u)
			if u == full {
				best[id] = 0
			} else if one[u]&other == 0 {
				must := two[u] & other
				w := queue[must]
				if u != v && must == 0 && best[addr(v, v)] >= 0 {
					w = prefer(w, v)
				}
				if w >= 0 {
					best[id] = best[addr(w, v)] + min(r-bits.OnesCount(uint(u)), classes[v])
					prev[id] = w
				}
			}
			if u == 0 {
				break
			}
		}
	}
	if best[0] < 0 {
		panic("no height chain")
	}
	p := make([]int, r)
	for v, u := 0, 0; u != full; {
		for a := u; a != 0; a &= a - 1 {
			p[bits.TrailingZeros(uint(a))]++
		}
		v, u = prev[addr(v, u)], v
	}
	return g.result(best[0], g.diameter, p), nil
}
