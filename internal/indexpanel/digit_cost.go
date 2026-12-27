//go:build !armprobe || digitprobe

package indexpanel

import "math/bits"

// One digit can address eight nonzero values with a byte of restart
// flags. The low bit (value 1) is always set.
const digitRadix = 9

type digitDelta struct {
	plus, minus cutMask
}

func difference(a, b cutMask) digitDelta {
	return digitDelta{cutMask{a.lo &^ b.lo, a.hi &^ b.hi}, cutMask{b.lo &^ a.lo, b.hi &^ a.hi}}
}
func (d digitDelta) same(x digitDelta) bool {
	return d.plus.lo == x.plus.lo && d.plus.hi == x.plus.hi &&
		d.minus.lo == x.minus.lo && d.minus.hi == x.minus.hi
}
func (d digitDelta) norm() int { return d.plus.count() + d.minus.count() }

// A residual may contain +2 or -2. Two signed unit codes are sufficient
// for such a column. Equal signs at the same column cancel.
func (d digitDelta) residual(x digitDelta) (digitDelta, digitDelta) {
	a, b := difference(d.plus, x.plus), difference(x.minus, d.minus)
	return a, b
}

type digitCost struct {
	bytes, touched, patches int
}

var digitInf = digitCost{bytes: 1 << 29}

func (c digitCost) add(d digitCost) digitCost {
	return digitCost{c.bytes + d.bytes, c.touched + d.touched, c.patches + d.patches}
}

func (c digitCost) better(d digitCost, weight int) bool {
	x, y := c.bytes+weight*c.touched, d.bytes+weight*d.touched
	return x < y || x == y && (c.touched < d.touched || c.touched == d.touched && c.patches < d.patches)
}

type digitOption struct {
	cost  digitCost
	delta digitDelta
}

type digitBucket struct {
	row, count uint16
}

type digitBuilder struct {
	rows   []cutMask
	slots  []digitBucket
	used   []uint16
	weight int
}

func (p *digitBuilder) delta(t, lag int) digitDelta {
	return difference(p.rows[t], p.rows[t-lag])
}

// Hashing never identifies two different deltas. On collision, compare
// against the representative row in the original mask array.
func (p *digitBuilder) insert(t, lag int) {
	d := p.delta(t, lag)
	u, v := d.plus, d.minus
	x := u.lo ^ bits.RotateLeft64(u.hi, 17) ^ bits.RotateLeft64(v.lo, 29) ^ bits.RotateLeft64(v.hi, 41)
	x = (x ^ (x >> 32)) * 0x9e3779b97f4a7c15
	mask := len(p.slots) - 1
	i := int(x>>32) & mask
	for {
		b := &p.slots[i]
		if b.count == 0 {
			b.row, b.count = uint16(t), 1
			p.used = append(p.used, uint16(i))
			return
		}
		if p.delta(int(b.row), lag).same(d) {
			b.count++
			return
		}
		i = (i + 1) & mask
	}
}

func adjustVotes(v *[128]int, x cutMask, n int) {
	for x.lo|x.hi != 0 {
		v[x.pop()] += n
	}
}

// Evaluate all possible descendant lengths s*u with 1 <= s <= maxSpan.
// A signed median minimizes the L1 part, including the price of writing
// the template once. Only observed vectors can earn exact-match credit.
func (p *digitBuilder) fit(u, v, first, lag, maxSpan int, out *[digitRadix]digitOption) {
	m := len(p.rows)
	n := m / v
	z := p.delta(first, lag)
	i := first + v
	for i < m && p.delta(i, lag).same(z) {
		i += v
	}
	if i >= m {
		zero := digitOption{digitCost{bytes: 1 + z.norm()}, z}
		for s := 1; s <= maxSpan; s++ {
			out[s] = zero
		}
		return
	}
	p.used = p.used[:0]
	for t := first; t < m; t += v {
		p.insert(t, lag)
	}
	var pos, neg [128]int
	var active cutMask
	total := 0
	for _, j := range p.used {
		b := p.slots[j]
		d := p.delta(int(b.row), lag)
		adjustVotes(&pos, d.plus, int(b.count))
		adjustVotes(&neg, d.minus, int(b.count))
		active.lo |= d.plus.lo | d.minus.lo
		active.hi |= d.plus.hi | d.minus.hi
		total += int(b.count) * d.norm()
	}
	var median digitDelta
	fixed := total
	for active.lo|active.hi != 0 {
		j := active.pop()
		pos[j], neg[j] = n+1-2*pos[j], n+1-2*neg[j]
		if pos[j] < 0 {
			median.plus.toggle(j)
			fixed += pos[j]
		} else if neg[j] < 0 {
			median.minus.toggle(j)
			fixed += neg[j]
		}
	}
	// If the median was observed too, its exact-match discount is
	// applied in the loop below. The undiscounted copy cannot win.
	for s := 1; s <= maxSpan; s++ {
		out[s] = digitOption{digitCost{1 + fixed + 4*n, n * s * u, n}, median}
	}
	for _, j := range p.used {
		b := p.slots[j]
		p.slots[j].count = 0
		d := p.delta(int(b.row), lag)
		cost := total
		for x := d.plus; x.lo|x.hi != 0; {
			cost += pos[x.pop()]
		}
		for x := d.minus; x.lo|x.hi != 0; {
			cost += neg[x.pop()]
		}
		bad := n - int(b.count)
		for s := 1; s <= maxSpan; s++ {
			c := digitCost{1 + cost + 4*bad, bad * s * u, bad}
			if c.better(out[s].cost, p.weight) {
				out[s] = digitOption{c, d}
			}
		}
	}
}

type digitStage struct {
	radix int
	reset byte
}

func (g digitStage) anchor(j int) bool { return g.reset&(1<<(j-1)) != 0 }

func (g digitStage) lag(j, step int) int {
	if g.anchor(j) {
		return j * step
	}
	return step
}

func (g digitStage) span(j, step int) int {
	t := j + 1
	for t < g.radix && !g.anchor(t) {
		t++
	}
	return (t - j) * step
}

// The next reset b closes a chain [a,b). Charge every mismatch
// at position j for its (b-j)*u affected outputs. In particular a
// reset decision for one position changes the price of others.
func (p *digitBuilder) edge(u, r int, mode DigitMode) (digitCost, digitStage) {
	var restart, prev [digitRadix][digitRadix]digitOption
	for j := 1; j < r; j++ {
		if mode != DigitStep || j == 1 {
			p.fit(u, u*r, u*j, u*j, r-j, &restart[j])
		}
		if j > 1 && mode != DigitReset {
			p.fit(u, u*r, u*j, u, r-j, &prev[j])
		}
	}
	var best [digitRadix + 1]digitCost
	var mask [digitRadix + 1]byte
	for b := 2; b <= r; b++ {
		best[b] = digitInf
		var tail digitCost
		for a := b - 1; a >= 1; a-- {
			if a == 1 || mode != DigitStep {
				c := best[a].add(restart[a][b-a].cost).add(tail)
				if c.better(best[b], p.weight) {
					best[b], mask[b] = c, mask[a]|(1<<(a-1))
				}
			}
			if mode == DigitReset {
				break
			}
			if a > 1 {
				tail = tail.add(prev[a][b-a].cost)
			}
		}
	}
	best[r].bytes += 2
	return best[r], digitStage{radix: r, reset: mask[r]}
}
