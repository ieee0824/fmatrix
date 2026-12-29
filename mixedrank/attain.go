package mixedrank

// A certificate for equality to the minimum component bound. Plain
// holds one unconstrained lower-bound minimizer. Sparse and Dense,
// when present, attain the same bound with the indicated execution.
// An absent mask proves strict inequality in the requested domain.
type Equality struct {
	Lower                int
	Plain, Sparse, Dense []bool
}

// Store the candidate component data only for the equality tests.
type partList struct {
	side  side
	t     int
	terms []term
}
type term struct {
	k, rank, gate int
	blocks        []int
}

func (s side) record(u, t int, parts []component, parent partition) partList {
	p := partList{side: s, t: t}
	keys := make([]int, len(parts))
	for j, n := range parent {
		if n < 0 {
			z := parts[j]
			gate := z.node
			if gate <= 1 {
				gate = -1
			}
			keys[j] = len(p.terms)
			p.terms = append(p.terms, term{z.k, z.rank, gate, make([]int, 0, -n)})
		}
	}
	for j := range parent {
		z := &p.terms[keys[parent.find(j)]]
		z.blocks = append(z.blocks, s.block(u, j))
	}
	return p
}

// Only at these private gate vertices do we interpret a residual
// reverse arc as positive flow. A row gate has candidates->gate and
// gate->sink. A column gate has the reversed network.
func (p partList) restrict(hard []implication, out, in [][]int) []implication {
	s := p.side
	adj, terminal := out, 1
	if !s.row {
		adj, terminal = in, 0
	}
	ban := func(v int) {
		h := implication{v, 1}
		if !s.row {
			h = implication{0, v}
		}
		hard = append(hard, h)
	}
	var v []uint16
	for _, c := range p.terms {
		if c.rank <= c.k {
			continue
		}
		if c.gate < 2 {
			panic("missing component gate")
		}
		edges := adj[c.gate]
		closed := false
		for _, e := range edges {
			if e == terminal {
				closed = true
				break
			}
		}
		if closed {
			continue
		}
		if v == nil {
			v = make([]uint16, s.dim)
		}
		// Flow on a saturated setup edge requires at least k distinct
		// positive-flow candidates. Each set of k is independent.
		var b basis
		for _, node := range edges {
			s.get(node-2, p.t, v)
			if at := b.reduce(v, nil); at >= 0 {
				b = b.insert(v, nil, at, node)
			}
			if len(b) > c.k {
				break
			}
		}
		if len(b) < c.k {
			panic("missing setup flow")
		}
		if len(b) > c.k {
			ban(c.gate)
			continue
		}
		for _, e := range c.blocks {
			s.get(e, p.t, v)
			if b.reduce(v, nil) >= 0 {
				ban(e + 2)
			}
		}
	}
	return hard
}

func closeSource(adj [][]int, n int) []bool {
	mark := make([]bool, len(adj))
	mark[0] = true
	queue := []int{0}
	for i := 0; i < len(queue); i++ {
		for _, v := range adj[queue[i]] {
			if mark[v] {
				continue
			}
			if v == 1 {
				return nil
			}
			mark[v] = true
			queue = append(queue, v)
		}
	}
	return mark[2 : n+2 : n+2]
}

// Attain tests whether each arithmetic cost can match the minimum
// component bound, with unrestricted assignment and arbitrary actual
// pivot subsets. Sparse equality does not depend on the pivot choices.
// The lower bound here excludes complementary independent-pair bounds.
func Attain(a []uint16, d Shape) (Equality, error) {
	g, err := field(a, d)
	if err != nil {
		return Equality{}, err
	}
	return g.attain(nil), nil
}

// AttainAtRank performs the same test among rank minimizers only.
// Supply any maximum independent witness. The target is still the
// unrestricted component bound. Plain need not be rank-minimal.
func AttainAtRank(a []uint16, d Shape, w []Pair) (Equality, error) {
	g, err := field(a, d)
	if err != nil {
		return Equality{}, err
	}
	f, ok := g.rankFace(w)
	if !ok {
		return Equality{}, ErrSplit
	}
	return g.attain(f.hard), nil
}

func (g grid) attain(hard []implication) Equality {
	n := g.nr * g.nc
	low := newTariff(n)
	var specs []partList
	for _, row := range []bool{true, false} {
		g.side(row).inspect(&low, nil, &specs)
	}
	mask, lb := low.solve()
	z := Equality{Lower: lb, Plain: mask}
	var arcs []implication
	vertices := low.net.Residual(func(i, j int) { arcs = append(arcs, implication{i, j}) })
	out, in := make([][]int, vertices), make([][]int, vertices)
	for _, edge := range arcs {
		out[edge.u] = append(out[edge.u], edge.v)
		in[edge.v] = append(in[edge.v], edge.u)
	}
	for _, p := range specs {
		hard = p.restrict(hard, out, in)
	}
	for _, e := range hard {
		out[e.u] = append(out[e.u], e.v)
	}
	z.Sparse = closeSource(out, n)
	if z.Sparse == nil {
		return z
	}

	clauses := make(binaryClauses, 2*vertices)
	clauses.force(0)
	clauses.force(3)
	for i, list := range out {
		for _, j := range list {
			clauses.imply(2*i, 2*j)
		}
	}
	for _, p := range specs {
		p.exclude(&clauses)
	}
	z.Dense = clauses.solution(n)
	return z
}
