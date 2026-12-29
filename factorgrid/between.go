package factorgrid

import (
	"math/bits"
	"slices"
	"unsafe"
)

// Between applies an intersection kernel across two complete layers.
// The input and output may have different lengths. Layers with the
// same weight have compatible colex coordinates in both transforms.
type Between struct {
	k, work  int
	row, col subsetBand
	diag     []int64
}

type subsetBand struct {
	n, size int
	offset  []int64
	labels  []place
}

func (b subsetBand) length() int {
	if b.labels != nil {
		return len(b.labels)
	}
	return b.n
}

func (b subsetBand) gather(v, x []int64, width, j int) {
	if b.labels == nil {
		for i := range b.n {
			v[i] = x[i*width+j]
		}
		return
	}
	for i := len(b.labels) - 1; i >= 0; i-- {
		s := b.labels[i]
		a := s.scale * x[i*width+j]
		if s.word < 0 {
			v[^s.word] += a
		} else {
			v[s.word] = a
		}
	}
}

func (b subsetBand) scatter(y, v []int64, width, j int) {
	if b.labels == nil {
		for i := range b.n {
			y[i*width+j] = v[i]
		}
		return
	}
	for i, s := range b.labels {
		y[i*width+j] = s.scale * v[s.index()]
	}
}

// CompileBetween uses all r-subsets for the output and all s-subsets
// for the input, in colex order. Both weights are between 1 and k/2.
// The min(r,s)+1 weights are indexed by min(r,s)-|X intersect Y|.
// They can be any int64 values, including zero and repeated values.
// No dense array, masks or lists of labels are created.
func CompileBetween(k, r, s int, weights []int64) (*Between, error) {
	if r < 1 || s < 1 || r > k/2 || s > k/2 || max(r, s) > bits.UintSize/2 || min(r, s) != len(weights)-1 {
		return nil, ErrShape
	}
	p := &Between{k: k, diag: slices.Clone(weights)}
	slices.Reverse(p.diag)
	differences(p.diag)
	for i, t := range [2]int{r, s} {
		u, err := CompileIntersection(k, make([]int64, t+1))
		if err != nil {
			return nil, err
		}
		b := subsetBand{n: u.n, size: u.size, offset: u.offset}
		if i == 0 {
			p.row = b
		} else {
			p.col = b
		}
		p.work = max(p.work, u.work)
	}
	if !p.countsFit() {
		return nil, ErrShape
	}
	return p, nil
}

// Compile builds a program for the physical matrix already checked.
func (l *Layers) Compile() (*Between, error) {
	if l == nil {
		return nil, ErrShape
	}
	w := make([]int64, len(l.weights))
	for i, a := range l.weights {
		w[i] = int64(a)
	}
	return l.CompileProfile(w)
}

// CompileProfile preserves the recovered labels and scales. Use
// their orientation and common-factor convention when changing w.
func (l *Layers) CompileProfile(w []int64) (*Between, error) {
	if l == nil {
		return nil, ErrShape
	}
	p, err := CompileBetween(l.k, l.r, l.s, w)
	if err != nil {
		return nil, err
	}
	p.row.labels = slices.Clone(l.rows)
	p.col.labels = slices.Clone(l.cols)
	if !p.countsFit() {
		return nil, ErrShape
	}
	return p, nil
}

func (p *Between) Rows() int    { return p.row.length() }
func (p *Between) Cols() int    { return p.col.length() }
func (p *Between) WorkLen() int { return p.work }
func (p *Between) RetainedBytes() uint64 {
	return uint64(unsafe.Sizeof(*p)) + 8*uint64(cap(p.diag)+cap(p.row.offset)+cap(p.col.offset)) +
		uint64(unsafe.Sizeof(place{}))*uint64(cap(p.row.labels)+cap(p.col.labels))
}

func (b subsetBand) downCost(k int) int {
	return (k - len(b.offset) + 1) * (b.size - b.n)
}
func (b subsetBand) upCost(k int) int { return b.downCost(k) + b.size - b.n }

func (p *Between) countsFit() bool {
	const limit = int(^uint(0) >> 1)
	a, b := p.row, p.col
	if len(a.labels) > limit-len(b.labels)-min(a.size, b.size) {
		return false
	}
	for range 2 {
		if a.downCost(p.k) > limit-b.upCost(p.k)-(a.length()-a.n) {
			return false
		}
		a, b = b, a
	}
	return true
}

func (p *Between) Stats() Stats          { return p.stats(p.col, p.row) }
func (p *Between) TransposeStats() Stats { return p.stats(p.row, p.col) }
func (p *Between) stats(in, out subsetBand) Stats {
	s := Stats{CoreRows: p.row.n, CoreCols: p.col.n, Multiplies: len(in.labels) + len(out.labels),
		Coefficients: len(p.diag), IndexBytes: 8 * (len(in.offset) + len(out.offset)),
		Additions: in.downCost(p.k) + out.upCost(p.k) + (in.length() - in.n)}
	end := in.size
	for i, d := range p.diag {
		if d != 1 {
			s.Multiplies += end - int(in.offset[i])
		}
		end = int(in.offset[i])
	}
	return s
}

// Mul and MulTranspose apply to row-major right sides. Overflow
// wraps as in Matrix.Mul. Both directions share the same WorkLen.
func (p *Between) Mul(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, false)
}
func (p *Between) MulTranspose(y, x []int64, width int, work []int64) error {
	return p.apply(y, x, width, work, true)
}

func (p *Between) apply(y, x []int64, width int, work []int64, tr bool) error {
	if p == nil || p.work == 0 || width < 1 {
		return ErrShape
	}
	in, out := p.col, p.row
	if tr {
		in, out = out, in
	}
	if len(x)/width != in.length() || len(x)%width != 0 || len(y)/width != out.length() || len(y)%width != 0 {
		return ErrShape
	}
	if len(work) < p.work {
		return ErrWork
	}
	size := max(in.size, out.size)
	v, ctl := work[:size], work[size:p.work]
	a, b := v[size-in.size:], v[size-out.size:]
	for j := range width {
		in.gather(a, x, width, j)
		in.sums(a, ctl, p.k, false)
		// The lower layers are suffixes with exactly the same offsets
		// from the end in both arrays. No move or reordering is needed.
		end := in.size
		for i, d := range p.diag {
			if d != 1 {
				t := a[in.offset[i]:end]
				for u := range t {
					t[u] *= d
				}
			}
			end = int(in.offset[i])
		}
		if out.size > in.size {
			clear(v[:out.size-in.size])
		}
		out.sums(b, ctl, p.k, true)
		out.scatter(y, b, width, j)
	}
	return nil
}

func (b subsetBand) sums(v, ctl []int64, k int, up bool) {
	t := len(b.offset)
	off, stack, tri := ctl[:t], ctl[t:2*t], ctl[2*t:]
	copy(off, b.offset)
	if up {
		streamUp(v, off, stack, tri, k)
	} else {
		streamDown(v, off, stack, tri, k)
	}
}
