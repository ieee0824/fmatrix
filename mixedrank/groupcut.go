package mixedrank

// GroupReport describes a field certificate for Grouped. Floor is
// the unconstrained minimum of the direction-component cut. If it is
// unattainable, the optimal product needs at least Floor+1 multiplies.
// Lower also includes a bound from independent pairs in the returned
// split. Neither number by itself guarantees an integer program.
type GroupReport struct {
	Floor, Lower int
	Attained     bool
}

// GroupCut finds the best bound from the direction cover and resolves
// its ties to obtain equality whenever possible. If every candidate
// component has rank <= 2, the returned assignment is always optimal
// across all splits and all original pivot choices for Grouped.
func GroupCut(a []uint16, d Shape) (Split, GroupReport, error) {
	g, err := field(a, d)
	if err != nil {
		return Split{}, GroupReport{}, err
	}
	low := newTariff(g.nr * g.nc)
	var specs []partList
	for _, row := range []bool{true, false} {
		s := g.side(row)
		start := len(specs)
		s.inspect(nil, nil, &specs)
		w := dirScratch{v: make([]uint16, s.dim), key: make([]byte, 2*s.dim), seen: make(map[string]int)}
		for i := start; i < len(specs); i++ {
			p := &specs[i]
			for j := range p.terms {
				w.build(&low, s, p.t, &p.terms[j])
			}
		}
	}
	z := low.equalities(specs, nil, false)
	rep := GroupReport{z.Lower, z.Lower, z.Sparse != nil}
	mask := z.Sparse
	if !rep.Attained {
		mask = z.Plain
		rep.Lower++
	}
	split, _ := g.certify(mask)
	rep.Lower = max(rep.Lower, g.lower(split.Witness))
	return split, rep, nil
}

type dirScratch struct {
	v           []uint16
	key         []byte
	seen        map[string]int
	reps, which []int
}

// Each physical nonzero costs one. Each occupied direction adds at
// least t-1, plus dim-t for at most t directions per component.
func (w *dirScratch) build(low *tariff, s side, pos int, c *term) {
	if c.rank == 0 {
		return
	}
	if c.rank == 1 {
		c.k = 1
		if len(c.blocks) == 1 {
			low.fixed(s.row, c.blocks[0], s.dim)
			return
		}
		c.gate = low.setup(s.row, s.dim, 1)
		for _, e := range c.blocks {
			low.add(s.row, e, c.gate, s.dim, 1)
		}
		return
	}
	clear(w.seen)
	w.reps = w.reps[:0]
	w.which = w.which[:0]
	for _, e := range c.blocks {
		s.get(e, pos, w.v)
		if !normalize(w.v, w.key) {
			panic("zero in nonzero component")
		}
		i, ok := w.seen[string(w.key)]
		if !ok {
			i = len(w.reps)
			w.reps = append(w.reps, e)
			w.seen[string(w.key)] = i
		}
		w.which = append(w.which, i)
	}

	// Simplification preserves connectedness. Nullity one then
	// implies a circuit. Otherwise two distinct directions suffice.
	c.k = 2
	if len(w.reps) <= c.rank+1 {
		c.k = c.rank
	}
	c.gate = low.setup(s.row, s.dim, c.k)
	if len(w.reps) == len(c.blocks) {
		for _, e := range c.blocks {
			low.add(s.row, e, c.gate, s.dim, c.k)
		}
		return
	}

	for i := range w.reps {
		u := low.net.Node()
		if i == 0 {
			c.first = u
		}
		low.fixed(s.row, u-2, c.k-1)
		if s.dim > c.k {
			fee := uint64(s.dim - c.k)
			if s.row {
				low.net.Add(u, c.gate, fee)
			} else {
				low.net.Add(c.gate, u, fee)
			}
		}
	}

	// Every assignment admits a cut costing at most the dense product.
	// Use a strictly higher price for an uncovered block. A direction
	// with no blocks cannot be needed: the unary fee is strictly positive.
	inf := uint64(len(s.a)) + 1
	for i, e := range c.blocks {
		low.fixed(s.row, e, 1)
		node := c.first + w.which[i]
		if s.row {
			low.net.Add(e+2, node, inf)
		} else {
			low.net.Add(node, e+2, inf)
		}
	}
	c.blocks = append(c.blocks[:0], w.reps...)
}
