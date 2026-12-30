package mixedrank

import "slices"

// For every optimal rank sum, the pairs assigned to each bundle are
// a basis there. It must bring along every block used in its coordinates.
// Collapse each selected pair onto its own block. Node 0 fixes row,
// 1 fixes column, 2+e is the variable for block e. An arc i->j means
// that choosing row at i requires row at j.
type implication struct{ u, v int }
type charges struct{ row, col int }
type face struct {
	hard   []implication
	sparse []charges
}

func (g grid) rankFace(w []Pair) (face, bool) {
	if len(w) > len(g.a) {
		return face{}, false
	}
	adj, ok := g.graph(w)
	if !ok {
		return face{}, false
	}
	h, sink := len(w), len(adj)-1
	seen := make([]bool, len(adj))
	seen[h] = true
	queue := []int{h}
	for i := 0; i < len(queue); i++ {
		for _, a := range adj[queue[i]] {
			if !seen[a.to] {
				seen[a.to] = true
				queue = append(queue, a.to)
			}
		}
	}
	if seen[sink] {
		return face{}, false
	}

	f := face{sparse: make([]charges, g.nr*g.nc)}
	for u, list := range adj {
		for _, a := range list {
			v := a.to
			switch {
			case u == h: // independent from all row pivots
				f.hard = append(f.hard, implication{v - h + 1, 1})
			case v == sink:
				f.hard = append(f.hard, implication{0, u - h + 1})

			case u < h:
				e, k := v-h-1, w[u].Block
				if e == k {
					f.sparse[e].row += g.Height
				} else {
					f.hard = append(f.hard, implication{e + 2, k + 2})
					f.sparse[e].row++
				}
			default:
				e, k := u-h-1, w[v].Block
				if e == k {
					f.sparse[e].col += g.Width
				} else {
					f.hard = append(f.hard, implication{k + 2, e + 2})
					f.sparse[e].col++
				}
			}
		}
	}
	return f, true
}

func (f face) close(n int) ([]bool, int) {
	t := newTariff(len(f.sparse))
	for _, e := range f.hard {
		t.net.Add(e.u, e.v, uint64(n)+1)
	}
	for i, c := range f.sparse {
		t.fixed(true, i, c.row)
		t.fixed(false, i, c.col)
	}
	return t.solve()
}

// WitnessCut accepts a maximum independent matching, for example
// the pairs from Assign with Exact. Among all rank-minimizing splits,
// choose one minimizing Q USING THESE PAIRS AS PIVOTS. Changing the
// witness can change that optimum. Use CompileWitness for execution.
func WitnessCut(a []uint16, d Shape, witness []Pair) (Split, int, error) {
	g, err := field(a, d)
	if err != nil {
		return Split{}, 0, err
	}
	f, ok := g.rankFace(witness)
	if !ok {
		return Split{}, 0, ErrSplit
	}
	mask, q := f.close(len(a))
	if q > len(a) {
		return Split{}, 0, ErrSplit
	}
	return Split{ByRow: mask, Witness: slices.Clone(witness)}, q, nil
}

// CompileWitness checks that the independent pairs span all assigned
// vectors, and uses only their assigned halves as pivots.
func CompileWitness(a []uint16, d Shape, s Split) (*Matrix, Stats, error) {
	g, err := field(a, d)
	if err != nil {
		return nil, Stats{}, err
	}
	p, z, err := factor(a, g, s, false, true)
	if err != nil {
		return nil, Stats{}, err
	}
	return &Matrix{p}, z, nil
}

// CompileWitnessLifted tries the corresponding integer pivots.
// If any coefficient in a bundle fails verification, that bundle is
// stored directly. A cut cost is for the field, before any fallbacks.
func CompileWitnessLifted(a []int64, d Shape, s Split) (*Integer, Stats, error) {
	if !d.valid(len(a)) {
		return nil, Stats{}, ErrShape
	}
	g := grid{d, Project(a), d.Rows / d.Height, d.Cols / d.Width}
	p, z, err := factor(a, g, s, true, true)
	if err != nil {
		return nil, Stats{}, err
	}
	return &Integer{p}, z, nil
}

type priority struct {
	flags []bool
	data  []int
}

func (s side) prefer(w []Pair) priority {
	flags := make([]bool, s.nr*s.nc*s.span)
	for _, x := range w {
		t := x.P
		if s.row {
			t = x.Q
		}
		flags[x.Block*s.span+t] = true
	}
	return priority{flags, make([]int, 0, s.other)}
}
func (p priority) order(list []int, t, span int) []int {
	if p.flags == nil {
		return list
	}
	v := p.data[:0]
	for _, chosen := range []bool{true, false} {
		for _, e := range list {
			if p.flags[e*span+t] == chosen {
				v = append(v, e)
			}
		}
	}
	return v
}
