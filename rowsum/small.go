package rowsum

import "math/bits"

// For at most five inputs, one 32-bit family encodes every outstanding
// target. Singleton masks are free. Eliminate the largest mask last:
// it can never be an operand for any of the other targets. Its two
// nonempty proper parts become smaller requirements, shared by all.
// This is a search over unrestricted disjoint additions, not tree shapes.
type choice struct{ cost, left uint8 }
type requirements map[uint32]choice

func need(mask int) uint32 {
	if mask&(mask-1) == 0 {
		return 0
	}
	return 1 << mask
}

func (m requirements) cost(s uint32) int {
	if s == 0 {
		return 0
	}
	if v, ok := m[s]; ok {
		return int(v.cost)
	}
	t := bits.Len32(s) - 1
	tail := s &^ (1 << t)
	lower := bits.OnesCount32(s)
	best := choice{cost: 32}
	for x := (t - 1) & t; x != 0; x = (x - 1) & t {
		y := t ^ x
		if x < y {
			break
		}
		sub := tail | need(x) | need(y)
		if v := 1 + m.cost(sub); v < int(best.cost) {
			best = choice{uint8(v), uint8(x)}
			if v == lower {
				break
			}
		}
	}
	m[s] = best
	return int(best.cost)
}

func (m requirements) build(s uint32, c *circuit, refs *[32]id) {
	if s == 0 {
		return
	}
	t := bits.Len32(s) - 1
	x := int(m[s].left)
	y := t ^ x
	m.build(s&^(1<<t)|need(x)|need(y), c, refs)
	refs[t] = c.add(refs[x], refs[y])
}

func small(a relation) circuit {
	m, k := a.rows, a.cols
	rev := m < k
	if rev {
		m, k = k, m
	}
	masks := make([]int, m)
	for _, e := range a.edges {
		i, j := e.row, e.col
		if rev {
			i, j = j, i
		}
		masks[i] |= 1 << j
	}
	var s uint32
	for _, t := range masks {
		s |= need(t)
	}
	dp := make(requirements)
	c := start(m, k)
	c.lower = dp.cost(s)
	var refs [32]id
	for j := range k {
		refs[1<<j] = id(j + 1)
	}
	dp.build(s, &c, &refs)
	for i, x := range masks {
		c.out[i] = refs[x]
	}
	if rev {
		return c.transpose()
	}
	return c
}
