package factorgrid

import "unsafe"

// ProfileCube is a vertical stack of 3^d square matrices on the
// r-subsets of k points. For the same input column it evaluates every
// coefficient vector c in {0,+1,-1}^d in
//
//	F(t) = 1 + [t=r] + sum_{j=1}^d c_j choose(t,j),
//	t = |row intersect column|.
//
// Profile i uses trits of i from least to most significant. Trit 2
// means -1. Each result block uses colex order with row-major RHS.
type ProfileCube struct {
	moments
	count, reverseWork int
	slots              []int
}

// CompileProfileCube checks all slice lengths and counts. It retains
// O(d+1) words even when a single product has many output blocks.
func CompileProfileCube(k, r, d int) (*ProfileCube, error) {
	a, ok := planMoments(k, r, d)
	if !ok || d < 1 {
		return nil, ErrShape
	}
	n := a.down.order
	slots := make([]int, d+1)
	p := 1
	for j := 1; j <= d; j++ {
		if p > maxBandWords/3/n {
			return nil, ErrShape
		}
		slots[j] = p
		p *= 3
	}
	if (d+1)*n > maxBandWords-a.work || a.adds > maxBandInt-p*n-(p-1)*n {
		return nil, ErrShape
	}
	return &ProfileCube{a, p, a.work + (d+1)*n, slots}, nil
}

// Order counts labels in one block. Rows counts the full stack.
func (p *ProfileCube) Order() int            { return p.down.order }
func (p *ProfileCube) Profiles() int         { return p.count }
func (p *ProfileCube) Rows() int             { return p.count * p.Order() }
func (p *ProfileCube) Cols() int             { return p.Order() }
func (p *ProfileCube) WorkLen() int          { return p.work }
func (p *ProfileCube) TransposeWorkLen() int { return p.reverseWork }
func (p *ProfileCube) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + uint64(cap(p.slots))*uint64(unsafe.Sizeof(int(0))) +
		uint64(cap(p.single))*uint64(unsafe.Sizeof(degreeBand{}))
}
func (p *ProfileCube) Stats() Stats {
	return Stats{CoreRows: p.Rows(), CoreCols: p.Cols(), Additions: p.adds + p.Rows(),
		IndexBytes: int(unsafe.Sizeof(int(0))) * len(p.slots)}
}
func (p *ProfileCube) TransposeStats() Stats {
	s := p.Stats()
	s.Additions += p.Rows() - p.Cols()
	return s
}

// Mul writes every product. y, x and work must be disjoint. The
// positive unit slots double as temporary storage for their moments.
// No coefficient table or temporary vector per profile is needed.
func (p *ProfileCube) Mul(y, x []int64, width int, work []int64) error {
	if p == nil || p.count == 0 || width < 1 || len(x)/width != p.Cols() || len(x)%width != 0 ||
		len(y)/width != p.Rows() || len(y)%width != 0 {
		return ErrShape
	}
	if len(work) < p.work {
		return ErrWork
	}
	for col := range width {
		p.expand(y, x, width, col, p.slots, work)
		for i := col; i < len(x); i += width {
			y[i] += x[i]
			for _, slot := range p.slots[1:] {
				step := slot * len(x)
				a := y[step+i]
				for j := i; j < step; j += len(x) {
					v := y[j]
					y[step+j] = v + a
					y[2*step+j] = v - a
				}
			}
		}
	}
	return nil
}

// Fold the tree in the opposite direction. The two child subtree
// sums contribute to both their parent and their signed digit sum.
// Visit digits in descending order: the first contribution to every
// digit comes from the root, so it needs no addition or clearing.
func (p *ProfileCube) fold(a, g []int64, stride, first int) int64 {
	v := g[0]
	for j := len(p.slots) - 1; j >= first; j-- {
		step := p.slots[j] * stride
		plus := p.fold(a, g[step:], stride, j+1)
		minus := p.fold(a, g[2*step:], stride, j+1)
		v += plus + minus
		index := p.Order() * j
		z := plus - minus
		if first == 1 {
			a[index] = z
		} else {
			a[index] += z
		}
	}
	return v
}

// MulTranspose contracts independent blocks of x to their sum of
// transposed products. Work needs TransposeWorkLen words. As in Mul,
// the three arrays must be disjoint. Both methods wrap modulo 2^64.
func (p *ProfileCube) MulTranspose(y, x []int64, width int, work []int64) error {
	if p == nil || p.count == 0 || width < 1 || len(x)/width != p.Rows() || len(x)%width != 0 ||
		len(y)/width != p.Cols() || len(y)%width != 0 {
		return ErrShape
	}
	if len(work) < p.reverseWork {
		return ErrWork
	}
	offset := p.reverseWork - p.work
	a, w := work[:offset], work[offset:]
	for col := range width {
		for i := range p.Order() {
			at := i*width + col
			v := p.fold(a[i:], x[at:], len(y), 1)
			a[i], y[at] = v, v
		}
		dst := bandStream{data: y, width: width, col: col, accumulate: true}
		p.reduce(&dst, a, 1, 0, w)
	}
	return nil
}
