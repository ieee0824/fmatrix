package factorgrid

// A wire is a single-assignment ID. Zero means the constant zero.
// The compiler removes dead expressions before assigning slots.
type wire int32

// Bounds both the 30-bit slot numbers and byte counts on 32-bit targets.
const linearMax = min(1<<28, maxBandInt/48)

type expression struct {
	a, b wire // negative b subtracts, zero b multiplies by c
	c    int64
}

type linearBuilder struct {
	inputs, limit int
	ops           []expression
	full          bool
}

func (b *linearBuilder) emit(e expression) wire {
	if len(b.ops) >= b.limit || len(b.ops) >= linearMax-b.inputs {
		b.full = true
		return 0
	}
	b.ops = append(b.ops, e)
	return wire(b.inputs + len(b.ops))
}
func (b *linearBuilder) add(x, y wire) wire {
	if x == 0 {
		return y
	}
	if y == 0 {
		return x
	}
	return b.emit(expression{a: x, b: y})
}
func (b *linearBuilder) sub(x, y wire) wire {
	if x == 0 {
		return b.scale(y, -1)
	}
	if y == 0 {
		return x
	}
	if x == y {
		return 0
	}
	return b.emit(expression{a: x, b: -y})
}
func (b *linearBuilder) scale(x wire, c int64) wire {
	if x == 0 || c == 0 {
		return 0
	}
	if c == 1 {
		return x
	}
	return b.emit(expression{a: x, c: c})
}

// An instruction uses three 32-bit words. A source's high bit marks
// its last forward read, which is also its first reverse write.
// Product instructions index the coefficient pool with their b field.
const (
	linearLast    uint32 = 1 << 31
	linearMinus   uint32 = 1 << 31
	linearProduct uint32 = 1 << 30
	linearIndex   uint32 = linearProduct - 1
)

type instruction struct {
	a, b, to uint32
}

type linearProgram struct {
	in, out                   []uint32
	code                      []instruction
	constants                 []int64
	work, adds, revAdds, mult int
}

func (b *linearBuilder) finish(roots []wire) (linearProgram, bool) {
	if b.full || b.inputs < 0 || b.inputs > linearMax || len(roots) > linearMax {
		return linearProgram{}, false
	}
	// Only live consumers affect the read counts.
	n := b.inputs
	count := make([]int, 1+n+len(b.ops))
	for _, v := range roots {
		if v > 0 {
			count[v]++
		}
	}
	live := 0
	for j := len(b.ops) - 1; j >= 0; j-- {
		if count[n+1+j] == 0 {
			continue
		}
		e := b.ops[j]
		count[e.a]++
		if e.b < 0 {
			count[-e.b]++
		} else if e.b > 0 {
			count[e.b]++
		}
		live++
	}
	p := linearProgram{in: make([]uint32, n), out: make([]uint32, len(roots)), code: make([]instruction, 0, live)}
	slot := make([]uint32, len(count))
	free := make([]uint32, 0)
	take := func(w wire) uint32 {
		if w == 0 {
			return 0
		}
		r := slot[w]
		count[w]--
		if count[w] == 0 {
			free = append(free, r)
			return r | linearLast
		}
		p.revAdds++
		return r
	}
	assign := func(i int) uint32 {
		var r uint32
		if j := len(free) - 1; j >= 0 {
			r = free[j]
			free = free[:j]
		} else {
			p.work++
			r = uint32(p.work)
		}
		slot[i] = r
		return r
	}
	for i := range p.in {
		if count[i+1] != 0 {
			p.in[i] = assign(i + 1)
		}
	}
	for j, e := range b.ops {
		end := n + 1 + j
		if count[end] == 0 {
			continue
		}
		g := instruction{a: take(e.a)}
		switch {
		case e.b == 0:
			g.to, g.b = linearProduct, uint32(len(p.constants))
			p.constants = append(p.constants, e.c)
			p.mult++
		case e.b < 0:
			g.to, g.b = linearMinus, take(-e.b)
			p.adds++
			if g.b&linearLast != 0 {
				// The first incoming term is negative, so the reverse
				// program subtracts it from zero.
				p.revAdds++
			}
		default:
			g.b = take(e.b)
			p.adds++
		}
		// Inputs can die on this instruction, including the case a==b.
		// Read both operands before reusing the most recently freed slot.
		g.to |= assign(end)
		p.code = append(p.code, g)
	}
	for i, v := range roots {
		p.out[i] = take(v)
	}
	if p.work > 0 {
		p.work++
	} // slot zero is shared by null inputs and outputs
	p.compact()
	return p, true
}

func (p *linearProgram) stats(reverse bool) Stats {
	adds := p.adds
	if reverse {
		adds = p.revAdds
	}
	return Stats{CoreRows: len(p.out), CoreCols: len(p.in), Additions: adds, Multiplies: p.mult,
		Coefficients: len(p.constants), IndexBytes: 4*(len(p.in)+len(p.out)) + 12*len(p.code)}
}
func (p *linearProgram) payload() uint64 {
	return 4*(uint64(cap(p.in))+uint64(cap(p.out))) + 12*uint64(cap(p.code)) + 8*uint64(cap(p.constants))
}
func (p *linearProgram) apply(y, x []int64, width int, w []int64, tr bool) error {
	m, n := len(p.out), len(p.in)
	if tr {
		m, n = n, m
	}
	if width < 1 || len(x)%width != 0 || len(x)/width != n || len(y)%width != 0 || len(y)/width != m {
		return ErrShape
	}
	if len(w) < p.work {
		return ErrWork
	}
	if p.work == 0 {
		clear(y)
		return nil
	}
	w = w[:p.work]
	w[0] = 0
	for j := range width {
		if tr {
			p.backward(y[j:], x[j:], width, w)
		} else {
			p.forward(y[j:], x[j:], width, w)
		}
	}
	return nil
}
func (p *linearProgram) forward(y, x []int64, width int, w []int64) {
	for i, k := range p.in {
		if k != 0 {
			w[k] = x[i*width]
		}
	}
	for _, g := range p.code {
		left := w[g.a&linearIndex]
		i := g.to & linearIndex
		switch g.to &^ linearIndex {
		case linearProduct:
			w[i] = left * p.constants[g.b]
		case linearMinus:
			w[i] = left - w[g.b&linearIndex]
		default:
			w[i] = left + w[g.b&linearIndex]
		}
	}
	for i, k := range p.out {
		y[i*width] = w[k&linearIndex]
	}
}

func linearReturn(w []int64, k uint32, v int64) {
	if k&linearLast != 0 {
		w[k&linearIndex] = v
	} else {
		w[k] += v
	}
}
func (p *linearProgram) backward(y, x []int64, width int, w []int64) {
	// Reverse the read order, including repeated roots and a==b.
	for i := len(p.out) - 1; i >= 0; i-- {
		if k := p.out[i]; k != 0 {
			linearReturn(w, k, x[i*width])
		}
	}
	for i := len(p.code) - 1; i >= 0; i-- {
		g := p.code[i]
		v := w[g.to&linearIndex]
		switch g.to &^ linearIndex {
		case linearProduct:
			v *= p.constants[g.b]
		case linearMinus:
			if g.b&linearLast != 0 {
				w[g.b&linearIndex] = -v
			} else {
				w[g.b] -= v
			}
		default:
			linearReturn(w, g.b, v)
		}
		linearReturn(w, g.a, v)
	}
	for i, k := range p.in {
		y[i*width] = w[k]
	}
}
