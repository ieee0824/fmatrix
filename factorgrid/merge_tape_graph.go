package factorgrid

// Restore single-assignment identities from the compact slot machine.
// All products in a merge program are scaled leaves, so these can be
// placed before every sum, even if the original program interleaved them.
type tapeProduct struct{ src, coefficient uint32 }
type tapeGate struct {
	x, y, uses, code int
	keep             bool
}
type tapeGraph struct {
	inputs   int
	products []tapeProduct
	gates    []tapeGate
	roots    []int
}

func unpackTape(p *linearProgram) tapeGraph {
	a := tapeGraph{inputs: len(p.in), products: make([]tapeProduct, 0, p.mult),
		gates: make([]tapeGate, 0, p.adds), roots: make([]int, len(p.out))}
	id := make([]int, max(1, p.work))
	for i, v := range p.in {
		if v != 0 {
			id[v] = i + 1
		}
	}
	atoms := len(p.in) + p.mult
	read := func(src uint32) int {
		x := id[src&linearIndex]
		if x > atoms {
			a.gates[x-atoms-1].uses++
		}
		return x
	}
	for _, e := range p.code {
		x := read(e.a)
		pos := e.to & linearIndex
		switch e.to &^ linearIndex {
		case linearProduct:
			if x < 1 || x > a.inputs {
				panic("non-leaf merge coefficient")
			}
			a.products = append(a.products, tapeProduct{uint32(x), e.b})
			id[pos] = a.inputs + len(a.products)
		case 0:
			y := read(e.b)
			if x == 0 || y == 0 {
				panic("empty merge operand")
			}
			a.gates = append(a.gates, tapeGate{x: x, y: y})
			id[pos] = atoms + len(a.gates)
		default:
			panic("non-additive merge rule")
		}
	}
	for i, x := range p.out {
		a.roots[i] = read(x)
	}
	return a
}

// Lengths are per sum and per output for an inlined tape. A binary
// tape has two sources per sum and one source per output. Zero is
// a valid output reference there, but never a term of an inlined sum.
type tapeStream struct {
	refs, lengths []uint32
	slots         int
}

func (a *tapeGraph) encode(binary bool, extra int) tapeStream {
	atoms := a.inputs + len(a.products)
	n := 0
	for i := range a.gates {
		g := &a.gates[i]
		if g.keep {
			n++
			g.code = atoms + n
		}
	}
	size := n + len(a.roots)
	refs := len(a.gates) + extra + size
	if !binary {
		for _, v := range a.roots {
			if v == 0 {
				refs--
			}
		}
	}
	t := tapeStream{slots: atoms + n + 1, refs: make([]uint32, 0, refs)}
	if !binary {
		t.lengths = make([]uint32, 0, size)
	}
	var todo []int
	emit := func(x, y int) {
		start := len(t.refs)
		todo = todo[:0]
		if y != 0 {
			todo = append(todo, y)
		}
		if x != 0 || binary {
			todo = append(todo, x)
		}
		for len(todo) > 0 {
			v := todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			if v > atoms {
				g := &a.gates[v-atoms-1]
				if !g.keep {
					todo = append(todo, g.y, g.x)
					continue
				}
				v = g.code
			}
			t.refs = append(t.refs, uint32(v))
		}
		if !binary {
			t.lengths = append(t.lengths, uint32(len(t.refs)-start))
		}
	}
	for _, g := range a.gates {
		if g.keep {
			emit(g.x, g.y)
		}
	}
	for _, x := range a.roots {
		emit(x, 0)
	}
	if len(t.refs) != refs {
		panic("tape length mismatch")
	}
	return t
}
