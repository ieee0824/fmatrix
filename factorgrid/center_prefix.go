package factorgrid

import "math/bits"

// Sweep row prefixes, keeping exact counts of processed intersections
// in the state. Column masks are sorted by the bits still to come.
// Dropping low bits preserves this order, so a cleared bucket per
// distinct count suffices. Reuse an input wire when it has no collision.
func (c *centerCompiler) prefix() {
	rows := linearOrder(len(c.rows), func(i int) uint64 { return bits.Reverse64(c.rows[i].mask ^ c.p) })
	cols := linearOrder(len(c.cols), func(i int) uint64 { return c.cols[i].mask ^ c.q })
	state := make([]centerLabel, len(cols))
	for j, i := range cols {
		y := c.cols[i]
		state[j] = centerLabel{mask: y.mask ^ c.q, value: y.value}
	}
	c.advance(rows, state)
}

func (c *centerCompiler) advance(rows []int, cols []centerLabel) {
	if !c.spend(uint64(len(cols))) {
		return
	}
	first, last := c.rows[rows[0]].mask^c.p, c.rows[rows[len(rows)-1]].mask^c.p
	// A single remaining row has a common prefix of length 64.
	d := bits.TrailingZeros64(first ^ last)
	prefix := uint64(1)<<d - 1
	next := make([]centerLabel, 0, len(cols))
	var seen [65]int
	for len(cols) > 0 {
		suffix := cols[0].mask &^ prefix
		start := len(next)
		for len(cols) > 0 && cols[0].mask&^prefix == suffix {
			z := cols[0]
			cols = cols[1:]
			t := z.offset + bits.OnesCount64(z.mask&prefix&first)
			if seen[t] == 0 {
				next = append(next, centerLabel{mask: suffix, offset: t, value: z.value})
				seen[t] = len(next)
			} else {
				i := seen[t] - 1
				next[i].value = c.add(next[i].value, z.value)
			}
		}
		if c.full {
			return
		}
		for _, z := range next[start:] {
			seen[z.offset] = 0
		}
	}
	if d == 64 {
		var out wire
		base := bits.OnesCount64(c.p & c.q)
		for _, v := range next {
			out = c.add(out, c.scale(v.value, c.delta.term(0, 0, v.offset-base)))
		}
		c.rows[rows[0]].value = out
		return
	}
	// Both extensions occur. A unary chain can always be advanced as a
	// single block: each state goes to just one bin before the next fork.
	br := 0
	for c.rows[rows[br]].mask>>d&1 == c.p>>d&1 {
		br++
	}
	c.advance(rows[:br], next)
	c.advance(rows[br:], next)
}
