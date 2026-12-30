package orbit

import "unsafe"

// Plan retains the signed tree and only the nonzero residuals.
// It is immutable and can be shared among independent callers.
type Plan struct {
	m, n, g int
	labels  []int32
	links   []link
	row     []int32
	coef    []int64
	stat    Stats
}

// Links are stored in child-before-parent order. A signed parent
// encodes the coefficient and a one-based column, zero at the root.
type link struct {
	column, parent, biasEnd, end int32
}

// Stats distinguishes the graph searched from the final representation.
// Candidates excludes the exact refit of the n selected edges.
type Stats struct {
	Candidates                              uint64
	SearchWeight, Price, Residuals, Offsets int
	RootEdges, Negative                     int
}

func (p *Plan) Rows() int    { return p.m }
func (p *Plan) Cols() int    { return p.n }
func (p *Plan) Groups() int  { return p.g }
func (p *Plan) Stats() Stats { return p.stat }

// RetainedBytes excludes input, output and worker memory.
func (p *Plan) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 4*uint64(cap(p.labels)+cap(p.row)) +
		uint64(unsafe.Sizeof(link{}))*uint64(cap(p.links)) + 8*uint64(cap(p.coef))
}

// Operations counts scalar product terms and updates per input
// vector in Mul. It charges multiplications by one and additions to
// a zero accumulator. Address arithmetic and copies are excluded.
func (p *Plan) Operations() (products, adds int) {
	products = p.stat.Residuals + p.stat.Offsets
	adds = products + p.n - p.stat.RootEdges
	return
}

func (w *compiler) emit(tree []edge) *Plan {
	p := &Plan{m: w.m, n: w.n, g: w.g, links: make([]link, w.n)}
	p.stat.Candidates = w.visits
	for _, e := range tree {
		p.stat.SearchWeight += e.cost
	}
	order := rootTree(tree, w.n)
	offsets := make([]int64, w.g)
	for i := range order {
		e := order[w.n-i-1]
		sign, n := w.fit(e.u, e.v)
		if w.g != 0 {
			w.loss(e.u, e.v, sign, offsets)
		}
		nz := 0
		for _, v := range offsets {
			if v != 0 {
				nz++
			}
		}
		if w.unit {
			n = 0
			for j := range w.m {
				v := w.a[j*w.n+e.v-1] - sign*w.at(j*w.n, e.u)
				if w.g != 0 {
					v -= offsets[w.group(j)]
				}
				if v != 0 {
					n++
				}
			}
		} else if w.opt.Objective == Arithmetic {
			n -= nz
		}
		if e.u == 0 {
			p.stat.RootEdges++
		}
		if sign < 0 {
			p.stat.Negative++
		}
		p.stat.Offsets += nz
		at := p.stat.Offsets + p.stat.Residuals
		p.stat.Residuals += n
		p.links[i] = link{int32(e.v - 1), int32(sign) * int32(e.u), int32(at), int32(at + n)}
	}
	if p.stat.Offsets > 0 && w.g > 1 {
		p.labels = make([]int32, w.m)
		for j, g := range w.labels {
			p.labels[j] = int32(g)
		}
	}
	n := p.stat.Residuals + p.stat.Offsets
	p.row = make([]int32, n)
	p.coef = make([]int64, n)
	pos := 0
	// Refit once more to emit only actual terms. The group
	// scratch is reused instead of reserving g*n possible offsets.
	for _, e := range p.links {
		parent := int(e.parent)
		sign := int64(1)
		if parent < 0 {
			sign = -1
			parent = -parent
		}
		if w.g != 0 {
			w.loss(parent, int(e.column)+1, sign, offsets)
		}
		for g, x := range offsets {
			if x != 0 {
				p.row[pos], p.coef[pos] = int32(g), x
				pos++
			}
		}
		if pos != int(e.biasEnd) {
			panic("orbit: inconsistent offset count")
		}
		for j := range w.m {
			x := w.a[j*w.n+int(e.column)] - sign*w.at(j*w.n, parent)
			if w.g != 0 {
				x -= offsets[w.group(j)]
			}
			if x != 0 {
				p.row[pos], p.coef[pos] = int32(j), x
				pos++
			}
		}
		if pos != int(e.end) {
			panic("orbit: inconsistent edge weight")
		}
	}
	p.stat.Price = p.stat.Residuals
	if w.opt.Objective == Arithmetic {
		products, adds := p.Operations()
		p.stat.Price = products + adds
		if w.unit {
			for _, v := range p.coef {
				if v == 1 || v == -1 {
					p.stat.Price--
				}
			}
		}
	}
	if p.stat.Price > p.stat.SearchWeight {
		panic("orbit: refit increased weight")
	}
	return p
}
