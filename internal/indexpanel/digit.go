//go:build !armprobe || digitprobe

package indexpanel

import "math/bits"

// DigitPlan describes the input in its original order. For every radix,
// a restart bitmap specifies how the digit's deltas form chains. The
// two tables contain the nominal product. Residuals repair intervals
// without rereading the original matrix or storing an ID per output.
type DigitPlan struct {
	m, k   int
	data   []byte
	direct *Direct8
	lut    *BinaryLUT
}

type DigitMode byte

const (
	DigitReset  DigitMode = iota + 1 // each digit value is relative to value zero
	DigitStep                        // every value is relative to the previous one
	DigitMix                         // minimize bytes, breaking ties by repair work
	DigitWork                        // additionally charge 8 per repaired row
	DigitWorkGo                      // identical plan, pure Go evaluation
)

func (p *DigitPlan) Encoded() bool { return p.direct == nil && p.lut == nil }

func (p *DigitPlan) Bytes() int {
	if p.direct != nil {
		return 1 + p.direct.Bytes()
	}
	if p.lut != nil {
		return 1 + p.lut.Bytes()
	}
	return len(p.data)
}

// Span is the number of consecutive rows in the inner table.
func (p *DigitPlan) Span() int {
	if !p.Encoded() {
		return 0
	}
	return int(p.data[1]) | int(p.data[2])<<8
}

func (p *DigitPlan) WorkLen4() int {
	if p.lut != nil {
		return p.lut.WorkLen4()
	}
	if p.direct != nil {
		return p.direct.WorkLen4()
	}
	q := p.Span()
	return 2 * (q + p.m/q)
}

type digitPath struct {
	cost        digitCost
	point, prev int
	stage       digitStage
}

func (p digitPath) better(q digitPath, weight int) bool {
	return p.cost.better(q.cost, weight) || p.cost == q.cost && p.point < q.point
}

type digitNode struct {
	u    int
	best [2]digitPath
}

// List only the divisors reachable by radices 2..9. Multiplication by
// at least two permits at most 15 stages in the 16-bit row domain.
func digitNodes(m int) []digitNode {
	n, count := m, 1
	for _, p := range [...]int{2, 3, 5, 7} {
		d := 1
		for n%p == 0 {
			n /= p
			d++
		}
		count *= d
	}
	if n != 1 || count < 3 {
		return nil
	}
	nodes := make([]digitNode, 0, count)
	for u := 1; u <= m; u++ {
		if m%u == 0 {
			nodes = append(nodes, digitNode{u: u, best: [2]digitPath{{cost: digitInf}, {cost: digitInf}}})
		}
	}
	return nodes
}

type digitChoice struct {
	stages   [16]digitStage
	count, q int
	cost     digitCost // includes BOTH tables
}

func (p *digitBuilder) solve(nodes []digitNode, mode DigitMode) digitChoice {
	m := len(p.rows)
	nodes[0].best[0].cost = digitCost{bytes: 4 + p.rows[0].count()}
	for i := range nodes {
		u := nodes[i].u
		if u > 1 && u < m {
			cross := digitPath{cost: nodes[i].best[0].cost, point: u, prev: i}
			cross.cost.bytes += 8 * (u + m/u)
			if cross.better(nodes[i].best[1], p.weight) {
				nodes[i].best[1] = cross
			}
		}
		for j := i + 1; j < len(nodes) && nodes[j].u <= digitRadix*u; j++ {
			v := nodes[j].u
			if v%u != 0 {
				continue
			}
			price, g := p.edge(u, v/u, mode)
			for layer, before := range nodes[i].best {
				if before.cost == digitInf {
					continue
				}
				after := digitPath{before.cost.add(price), before.point, i, g}
				if after.better(nodes[j].best[layer], p.weight) {
					nodes[j].best[layer] = after
				}
			}
		}
	}
	last := len(nodes) - 1
	result := digitChoice{q: nodes[last].best[1].point, cost: nodes[last].best[1].cost}
	for layer := 1; last != 0; {
		x := nodes[last].best[layer]
		if x.prev == last {
			layer = 0
			continue
		}
		result.stages[result.count] = x.stage
		result.count++
		last = x.prev
	}
	for i, j := 0, result.count-1; i < j; i, j = i+1, j-1 {
		result.stages[i], result.stages[j] = result.stages[j], result.stages[i]
	}
	return result
}

func digitInput(a []int8, m, k int, mode DigitMode) (digitBuilder, int, error) {
	p := digitBuilder{rows: make([]cutMask, m)}
	degree := 0
	for i := range m {
		row := &p.rows[i]
		for j, x := range a[i*k : (i+1)*k] {
			if uint8(x) > 1 {
				return digitBuilder{}, 0, ErrShape
			}
			if x != 0 {
				row.toggle(j)
			}
		}
		z := row.count()
		if i == 0 {
			degree = z
		} else if z != degree {
			degree = -1
		}
	}
	if mode == DigitWork || mode == DigitWorkGo {
		p.weight = 8
	}
	// At most m/2 observations per residue class. No Go maps, including
	// on the freestanding ARM target. Each occupied index fits uint16.
	p.slots = make([]digitBucket, 1<<bits.Len(uint(m-1)))
	p.used = make([]uint16, 0, m/2)
	return p, degree, nil
}

func (d digitDelta) put(out []byte) int {
	n := 0
	for x := d.plus; x.lo|x.hi != 0; {
		out[n] = byte(x.pop())
		n++
	}
	for x := d.minus; x.lo|x.hi != 0; {
		out[n] = byte(x.pop()) | 128
		n++
	}
	return n
}

// Prefix: mode, inner table size (little endian u16), count and
// columns of row zero. Then (radix, reset bitmap, signed lists) for
// successive digits until their product reaches m. Pack residuals
// backwards from the end. They commute under modular addition.
func (p *digitBuilder) encode(c digitChoice, mode DigitMode) []byte {
	size := c.cost.bytes - 8*(c.q+len(p.rows)/c.q)
	data := make([]byte, size)
	data[0], data[1], data[2] = byte(mode), byte(c.q), byte(c.q>>8)
	base := digitDelta{plus: p.rows[0]}
	data[3] = byte(base.put(data[4:]))
	at, end, u, id := 4+int(data[3]), size, 1, 0
	for _, g := range c.stages[:c.count] {
		data[at], data[at+1] = byte(g.radix), g.reset
		at += 2
		v := u * g.radix
		for j := 1; j < g.radix; j++ {
			first, lag, s := j*u, g.lag(j, u), g.span(j, 1)
			var choices [digitRadix]digitOption
			p.fit(u, v, first, lag, s, &choices)
			d := choices[s].delta
			data[at] = byte(d.put(data[at+1:]))
			at += 1 + int(data[at])
			if choices[s].cost.patches != 0 {
				for t := first; t < len(p.rows); t += v {
					x := p.delta(t, lag)
					if x.same(d) {
						continue
					}
					a, b := x.residual(d)
					n := a.norm() + b.norm()
					end -= 4 + n
					data[end], data[end+1] = byte(t), byte(t>>8)
					// 1..256 signed codes, including +/-2. id < 8*16.
					data[end+2], data[end+3] = byte(id), byte(n-1)
					w := a.put(data[end+4:])
					b.put(data[end+4+w:])
				}
			}
			id++
		}
		u = v
	}
	if end != at {
		panic("digit admission and serialization disagree")
	}
	return data
}

// PackDigits returns an exact plan for binary rows with k<=128.
// The sorted divisor graph is used only in setup. For a prime factor
// above 7, no interior split or a costly code, keep a conventional
// plan: direct when the degree is constant, an eight-bit LUT otherwise.
func PackDigits(a []int8, m, k int, mode DigitMode) (*DigitPlan, error) {
	if m < 1 || m > 65535 || k < 1 || k > 128 || len(a) != m*k ||
		mode < DigitReset || mode > DigitWorkGo {
		return nil, ErrShape
	}
	p := &DigitPlan{m: m, k: k}
	b, d, err := digitInput(a, m, k, mode)
	if err != nil {
		return nil, err
	}
	if nodes := digitNodes(m); len(nodes) > 0 {
		c := b.solve(nodes, mode)
		baseline := (m + 2048) * ((k + 7) / 8)
		if d >= 0 {
			baseline = d * m
		}
		if c.cost.bytes+b.weight*c.cost.touched < baseline {
			p.data = b.encode(c, mode)
			return p, nil
		}
	}
	if d >= 0 {
		p.direct, err = PackDirect(a, m, k)
	} else {
		p.lut, err = PackBinaryLUT(a, m, k, 8)
	}
	return p, err
}
