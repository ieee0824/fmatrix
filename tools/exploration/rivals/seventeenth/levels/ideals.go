package levels

import (
	"encoding/binary"
	"slices"
)

// Include only heights satisfying all root distance bounds, with one
// distinguished first minimum. Each legal partial assignment extends
// to the remaining roots by the minimum of its distance cones (clipped
// above at h). In particular no as-yet unset root must also be zero.
func (g *Graph) heightSet(h, limit int) ([][]int, error) {
	r := len(g.dist)
	p := make([]int, r)
	var all [][]int
	for zero := range r {
		var visit func(i int) bool
		p[zero] = 0
		visit = func(i int) bool {
			if i == r {
				if len(all) == limit {
					return false
				}
				all = append(all, slices.Clone(p))
				return true
			}
			if i == zero {
				return visit(i + 1)
			}
			low, high := 0, min(h, g.dist[zero][i])
			if i < zero {
				low = 1
			}
			for j := 0; j < i; j++ {
				low = max(low, p[j]-g.dist[j][i])
				high = min(high, p[j]+g.dist[j][i])
			}
			for t := low; t <= high; t++ {
				p[i] = t
				if !visit(i + 1) {
					return false
				}
			}
			return true
		}
		if !visit(0) {
			return nil, ErrBudget
		}
	}
	return all, nil
}

type step struct{ low, high int }

// Ideals uses a sparse version of Levels. For each height and root,
// propagate only along admissible increments. A threshold vector is
// itself Lipschitz. It has no normalized successors if all entries
// are positive.
func (g *Graph) Ideals(maxSpan, limit int) (Result, error) {
	if limit < 1 {
		return Result{}, ErrBudget
	}
	h := g.diameter
	if maxSpan >= 0 {
		h = min(h, maxSpan)
	}
	r := len(g.dist)
	states, err := g.heightSet(h, limit)
	if err != nil {
		return Result{}, err
	}
	scratch := make([]byte, 0, r)
	key := func(p []int) string {
		scratch = scratch[:0]
		for _, v := range p {
			scratch = binary.AppendUvarint(scratch, uint64(v))
		}
		return string(scratch)
	}
	table := make(map[string]int, len(states))
	for id, p := range states {
		table[key(p)] = id
	}
	want := make([]int, r)
	base, hist := g.events(h, len(states), func(v, t int) int {
		for i, d := range g.dist {
			want[i] = max(0, t-d[v])
		}
		if slices.Min(want) > 0 {
			return -1
		}
		id, ok := table[key(want)]
		if !ok {
			panic("missing threshold")
		}
		return id
	})
	// An event reaches a state exactly once, adding missing levels
	// in order (level, root). No intermediate violates the distances.
	steps := make([][]step, h*r)
	for id, p := range states {
		for i, x := range p {
			if x == 0 {
				continue
			}
			p[i]--
			if j, ok := table[key(p)]; ok {
				slot := (x-1)*r + i
				steps[slot] = append(steps[slot], step{j, id})
			}
			p[i]++
		}
	}
	for _, line := range hist {
		for _, group := range steps {
			for _, e := range group {
				line[e.high] += line[e.low]
			}
		}
	}
	best, at := -1, 0
	for id, p := range states {
		value := base + hist[h][id]
		for _, line := range hist[:h] {
			value += min(r, line[id])
		}
		for _, x := range p {
			value -= x
		}
		if value > best {
			best, at = value, id
		}
	}
	return g.result(best, h, states[at]), nil
}
