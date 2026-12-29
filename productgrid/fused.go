package productgrid

import "unsafe"

// Fusion chooses the arithmetic on two equal binary axes, after
// folding their new order into the input and output permutations.
type Fusion uint8

const (
	// FuseDirect applies both two-point formulas within one four-point tile.
	FuseDirect Fusion = iota
	// FuseShared uses one sum on each pair, then each delta correction.
	FuseShared
	// FuseOuter uses a rank-one update of a signed permutation.
	FuseOuter
	// FuseMinOps uses the fewest scalar adds plus multiplies of these
	// three formulas, not necessarily the fastest one.
	FuseMinOps
)

type twostep struct {
	q, correction int64
	mode          Fusion
}

// Fused keeps two equal binary axes together. Unmatched binary
// axes use the direct rule if Delta>1, the sum rule otherwise.
// Larger axes use the same sum rule as Matrix. All methods support
// concurrent calls given independent output and work buffers.
type Fused struct {
	rows, cols []slot
	tiles      []twostep
	rest       []Axis
	cost       Stats
}

// FusePairs returns a new immutable program without referring to
// the original input or retaining the Matrix. DirectPairs settings
// have no effect on the selected arithmetic.
func (p *Matrix) FusePairs(mode Fusion) (*Fused, error) {
	if p == nil || len(p.rows) < 2 || mode > FuseMinOps {
		return nil, ErrShape
	}
	n := len(p.rows)
	f := &Fused{cost: Stats{Order: n, Axes: len(p.axes), Multiplies: 2 * n},
		rows: make([]slot, n), cols: make([]slot, n)}
	stride := make([]int, len(p.axes))
	index := 1
	for i, g := range p.axes {
		stride[i] = index
		index *= g.Width
	}
	// At most log2(n) binary axes. A small deterministic scan avoids
	// making the memory layout depend on hash table iteration.
	order := make([]int, 0, len(p.axes))
	paired := make([]bool, len(p.axes))
	for i, g := range p.axes {
		if paired[i] || g.Width != 2 {
			continue
		}
		for j := i + 1; j < len(p.axes); j++ {
			if paired[j] || g != p.axes[j] {
				continue
			}
			order = append(order, i, j)
			paired[i], paired[j] = true, true
			r := mode
			if r == FuseMinOps {
				r = FuseOuter
				if g.Delta == 1 {
					r = FuseShared
				}
			}
			q := g.Delta + 1
			f.tiles = append(f.tiles, twostep{q, q*q - 1, r})
			switch r {
			case FuseDirect:
				f.cost.Multiplies += 2 * n
				f.cost.Additions += 2 * n
			case FuseShared:
				if g.Delta != 1 {
					f.cost.Multiplies += 2 * n
				}
				f.cost.Additions += 3 * n
			case FuseOuter:
				f.cost.Multiplies += 6 * (n / 4)
				f.cost.Additions += 7 * (n / 4)
			}
			break
		}
	}
	for i, g := range p.axes {
		if paired[i] {
			continue
		}
		order = append(order, i)
		f.rest = append(f.rest, g)
		if g.Delta != 1 {
			f.cost.Multiplies += n
		}
		if g.Width == 2 && g.Delta != 1 {
			f.cost.Additions += n
		} else {
			f.cost.Additions += 2*n - n/g.Width
		}
	}
	// Mixed-radix carry: the total number of updated digits is < 2n.
	digit := make([]int, len(p.axes))
	old := 0
	for i := range n {
		f.rows[i], f.cols[i] = p.rows[old], p.cols[old]
		for _, a := range order {
			digit[a]++
			old += stride[a]
			if digit[a] < p.axes[a].Width {
				break
			}
			old -= digit[a] * stride[a]
			digit[a] = 0
		}
	}
	return f, nil
}

// Tiles counts the disjoint pairs of axes. Each acts on n/4 tiles.
func (f *Fused) Tiles() int { return len(f.tiles) }

// Stats counts scalar operations per right column, including endpoint scales.
func (f *Fused) Stats() Stats { return f.cost }

// WorkLen is independent of the number of right columns.
func (f *Fused) WorkLen() int { return len(f.rows) }

// RetainedBytes counts the plan and the capacities of its owned arrays.
func (f *Fused) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*f)) +
		uint64(cap(f.rows)+cap(f.cols))*uint64(unsafe.Sizeof(slot{})) +
		uint64(cap(f.tiles))*uint64(unsafe.Sizeof(twostep{})) +
		uint64(cap(f.rest))*uint64(unsafe.Sizeof(Axis{}))
}

// Mul uses the same shape and aliasing rules as Matrix.Mul.
func (f *Fused) Mul(y, x []int64, width int, work []int64) error {
	return f.product(y, x, width, work, false)
}

// MulTranspose uses the same shape and aliasing rules as Matrix.MulTranspose.
func (f *Fused) MulTranspose(y, x []int64, width int, work []int64) error {
	return f.product(y, x, width, work, true)
}
func (f *Fused) product(y, x []int64, width int, work []int64, reverse bool) error {
	if f == nil || len(f.rows) < 2 || width < 1 || len(x)/width != len(f.rows) || len(x)%width != 0 || len(y) != len(x) {
		return ErrShape
	}
	n := len(f.rows)
	if len(work) < n {
		return ErrWork
	}
	in, out := f.cols, f.rows
	if reverse {
		in, out = out, in
	}
	buf := work[:n]
	for j := range width {
		for i, q := range in {
			buf[i] = q.scale * x[q.index*width+j]
		}
		step := 1
		for _, h := range f.tiles {
			h.apply(buf, step)
			step *= 4
		}
		for _, g := range f.rest {
			applyAxis(buf, step, g, g.Delta != 1)
			step *= g.Width
		}
		for i, q := range out {
			y[q.index*width+j] = q.scale * buf[i]
		}
	}
	return nil
}

// All three circuits read and write each group of four values once.
// In the outer circuit v=(1,q,q,1) and P(a,b,c,d)=(a,-c,-b,d).
// B(q) tensor B(q) = v*v^T + (q*q-1)*P over the integers.
func (stage twostep) apply(buf []int64, s int) {
	q, d := stage.q, stage.q-1
	for j := 0; j < len(buf); j += 4 * s {
		u := buf[j:][:4*s]
		a, b, c, e := u[:s], u[s:2*s], u[2*s:3*s], u[3*s:]
		switch {
		case stage.mode == FuseOuter:
			k := stage.correction
			for i, x := range a {
				y, z, t := b[i], c[i], e[i]
				w := (x + t) + q*(y+z)
				g := q * w
				a[i], b[i], c[i], e[i] = w+k*x, g-k*z, g-k*y, w+k*t
			}
		case stage.mode == FuseDirect:
			for i, x := range a {
				y, z, t := b[i], c[i], e[i]
				l, m, r, h := q*x+y, x+q*y, q*z+t, z+q*t
				a[i], b[i], c[i], e[i] = q*l+r, q*m+h, l+q*r, m+q*h
			}
		case d == 1:
			for i, x := range a {
				y, z, t := b[i], c[i], e[i]
				p, v := x+y, z+t
				l, m, r, h := p+x, p+y, v+z, v+t
				p, v = l+r, m+h
				a[i], b[i], c[i], e[i] = p+l, v+m, p+r, v+h
			}
		default:
			for i, x := range a {
				y, z, t := b[i], c[i], e[i]
				p, v := x+y, z+t
				l, m, r, h := p+d*x, p+d*y, v+d*z, v+d*t
				p, v = l+r, m+h
				a[i], b[i], c[i], e[i] = p+d*l, v+d*m, p+d*r, v+d*h
			}
		}
	}
}
