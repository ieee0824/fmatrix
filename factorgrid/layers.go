package factorgrid

import "slices"

// Layers describes the recovered row and column labels of a complete
// intersection matrix. Row and column weights need not coincide.
// It owns its labels and coefficients and drops the physical matrix.
type Layers struct {
	k, r, s    int
	rows, cols []place
	weights    []uint64
}

// RecognizeLayers accepts A[i,j]=a[i]*b[j]*w[d(X[i],Y[j])] for
// independent permutations and repetitions of every r- and s-subset
// of the same k points. The index is d=min(r,s)-|X intersect Y|.
// Weights w are distinct positive integers, a and b nonzero integers.
// Each side is normalized to a weight in [1,k/2] by complementation.
// Profiles need not be unique. The returned explanation is checked
// against all cells. Cost: O(m*n) fixed-word operations, O(m+n) words.
func RecognizeLayers(a []int64, m, n int) (*Layers, error) {
	v, err := source(a, m, n)
	if err != nil {
		return nil, err
	}
	p, ok := inspectLayers(v)
	if !ok {
		return nil, ErrJohnson
	}
	w, adj, ok := p.orderColors()
	if !ok {
		return nil, ErrJohnson
	}
	row, col := p.recoverRanks(w, adj)
	if row == nil || col == nil || !p.verifyCross(w, row, col) {
		return nil, ErrJohnson
	}
	q := &Layers{k: p.small.k, r: p.small.r, s: p.large.r, weights: w}
	q.rows = p.left.places(row, p.rowscale, v.a, p.rs, false)
	q.cols = p.right.places(col, p.colscale, v.a, p.cs, v.a[0] < 0)
	if p.flipped {
		q.rows, q.cols = q.cols, q.rows
		q.r, q.s = q.s, q.r
	}
	return q, nil
}

// Profile returns the primitive weights in order of increasing
// deficit, with the orientation of the recovered explanation.
func (p *Layers) Profile() []uint64 { return slices.Clone(p.weights) }
func (p *Layers) GroundSize() int   { return p.k }
func (p *Layers) RowWeight() int    { return p.r }
func (p *Layers) ColumnWeight() int { return p.s }

func (c layerClasses) places(rank []int, factor []uint64, a []int64, stride int, flip bool) []place {
	out := make([]place, len(c.ids))
	for i, id := range c.ids {
		j := rank[id]
		if c.rep[id] != i {
			j = ^j
		}
		out[i] = place{j, signed(factor[i], (a[i*stride] < 0) != flip)}
	}
	return out
}

// Every cell has already passed the sign and divisibility tests of
// source and level. Compare the exact quotient. The number of small
// row points outside column zero gives the initial deficit.
func (p *layerPanel) verifyCross(w []uint64, row, col []int) bool {
	member := make([]bool, p.small.k)
	tree := p.large.parents(member)
	d := make([]int, len(tree))
	for i, x := range p.left.ids {
		p.small.unrank(row[x], member)
		outside := 0
		for _, one := range member[p.large.r:] {
			if one {
				outside++
			}
		}
		distances(tree, member, outside, d)
		for j, y := range p.right.ids {
			if p.cell(i, j) != w[d[col[y]]] {
				return false
			}
		}
	}
	return true
}
