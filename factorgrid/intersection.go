package factorgrid

import (
	"math/bits"
	"slices"
	"unsafe"
)

// Intersection represents an unscaled matrix on all r-subsets in
// colex order. Retained storage is linear in r. It never stores the
// dense matrix, the input/output permutations or a list of intervals.
type Intersection struct {
	k, n, size, work int
	offset, diag     []int64
}

// CompileIntersection takes weights in order of increasing distance
// d(X,Y)=r-|X intersect Y|. Here r=len(weights)-1 and 1<=r<=k/2.
// Element counts must fit int, and the required int64 arrays must
// have byte lengths representable by int. No input or workspace is
// allocated here. Check WorkLen and Order against available memory
// before making those arrays.
func CompileIntersection(k int, weights []int64) (*Intersection, error) {
	const limit = int(^uint(0) >> 1)
	const maxWords = limit / 8
	r := len(weights) - 1
	if k < 2 || r < 1 || r > k/2 || r > bits.UintSize/2 || k > maxWords {
		return nil, ErrShape
	}
	p := &Intersection{k: k, offset: make([]int64, r+1), diag: slices.Clone(weights)}
	n := 1
	for j := 0; j <= r; j++ {
		if j > 0 {
			a, b := uint64(k-j+1), uint64(j)
			g := gcd(a, b)
			// The remaining denominator divides C(k,j-1).
			n /= int(b / g)
			if a/g > uint64(maxWords/n) {
				return nil, ErrShape
			}
			n *= int(a / g)
		}
		if n > maxWords-p.size {
			return nil, ErrShape
		}
		p.size += n
		p.offset[j] = int64(p.size)
	}
	p.n = n
	ctl := 2*(r+1) + (r+1)*(r+2)/2
	if p.size > maxWords-ctl || (2*(k-r)+1) > limit/(p.size-n) {
		return nil, ErrShape
	}
	p.work = p.size + ctl
	for j := range p.offset {
		p.offset[j] = int64(p.size) - p.offset[j]
	}
	slices.Reverse(p.diag)
	differences(p.diag)
	return p, nil
}

// Order is C(k,r), the length of each input and output column.
func (p *Intersection) Order() int { return p.n }

// WorkLen counts int64 elements, independent of the number of columns.
func (p *Intersection) WorkLen() int { return p.work }
func (p *Intersection) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 8*uint64(cap(p.offset)+cap(p.diag))
}
func (p *Intersection) Stats() Stats {
	r := len(p.diag) - 1
	s := Stats{CoreRows: p.n, CoreCols: p.n, Coefficients: r + 1, IndexBytes: 8 * len(p.offset),
		Additions: (2*(p.k-r) + 1) * (p.size - p.n)}
	end := p.size
	for j, a := range p.offset {
		if p.diag[j] != 1 {
			s.Multiplies += end - int(a)
		}
		end = int(a)
	}
	return s
}
func (p *Intersection) TransposeStats() Stats { return p.Stats() }

// Mul applies the symmetric kernel to row-major right sides. Arithmetic
// and aliasing follow Matrix.Mul. A single work array can be reused.
func (p *Intersection) Mul(y, x []int64, width int, work []int64) error {
	if p == nil || p.n == 0 || width < 1 || len(x) != len(y) || len(x)/width != p.n || len(x)%width != 0 {
		return ErrShape
	}
	if len(work) < p.work {
		return ErrWork
	}
	for col := range width {
		for i := range p.n {
			work[i] = x[i*width+col]
		}
		p.transform(work)
		for i := range p.n {
			y[i*width+col] = work[i]
		}
	}
	return nil
}

// MulWorkspace uses the first Order() words of work for both the
// input and output of a single column. The remaining words need
// not be initialized. This also permits gather and scatter with
// a caller-supplied ordering without an extra copy of the vector.
func (p *Intersection) MulWorkspace(work []int64) error {
	if p == nil || p.n == 0 {
		return ErrShape
	}
	if len(work) < p.work {
		return ErrWork
	}
	p.transform(work)
	return nil
}

func (p *Intersection) transform(work []int64) {
	u := len(p.offset)
	v, ctl := work[:p.size], work[p.size:p.work]
	off, stack, tri := ctl[:u], ctl[u:2*u], ctl[2*u:]
	copy(off, p.offset)
	streamDown(v, off, stack, tri, p.k)
	end := p.size
	for j, a := range off {
		if d := p.diag[j]; d != 1 {
			z := v[a:end]
			for i := range z {
				z[i] *= d
			}
		}
		end = int(a)
	}
	streamUp(v, off, stack, tri, p.k)
}

// MulTranspose is identical because the two label orders agree.
func (p *Intersection) MulTranspose(y, x []int64, width int, work []int64) error {
	return p.Mul(y, x, width, work)
}
