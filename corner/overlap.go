package corner

import "unsafe"

// OverlapPlan enumerates all positive-length intersections of the
// nonzero levels of X and Y. This is a direct interval-join control
// for StarPlan. Work is linear in the input, output and pair counts.
type OverlapPlan struct {
	m, k, n     int
	left, right []level
}

// PrepareOverlaps converts each mixed difference stream into its
// nonzero constant levels in increasing order of their starts.
func PrepareOverlaps(a, b *Matrix) (*OverlapPlan, error) {
	if err := compatible(a, b); err != nil {
		return nil, err
	}
	p := &OverlapPlan{m: a.m, k: a.n, n: b.n}
	if len(a.data) > 0 && len(b.data) > 0 {
		p.left, _ = levels(timeOrder(a.data, p.k), p.m, p.k)
		p.right, _ = levels(b.data, p.n, p.k)
	}
	return p, nil
}

// Dims reports the logical dimensions of A and B.
func (p *OverlapPlan) Dims() (m, k, n int) { return p.m, p.k, p.n }

// Bytes counts the retained backing arrays on the current target.
func (p *OverlapPlan) Bytes() int64 {
	return (int64(cap(p.left)) + int64(cap(p.right))) * int64(unsafe.Sizeof(level{}))
}

// Mul takes the earlier-starting interval as the outer loop, with
// ties assigned to the left. A shared advancing lower bound keeps
// pairs with equal endpoints and zero intersection out of the sum.
func (p *OverlapPlan) Mul(dst []int64) error {
	if p == nil || !fits(len(dst), p.m, p.n) {
		return ErrShape
	}
	clear(dst)
	if len(p.left) == 0 {
		return nil
	}
	lo := 0
	for i := range p.left {
		x := &p.left[i]
		for lo < len(p.right) && p.right[lo].from < x.from {
			lo++
		}
		base := int(x.owner) * p.n
		for j := lo; j < len(p.right) && p.right[j].from < x.to; j++ {
			y := &p.right[j]
			dst[base+int(y.owner)] += x.value * y.value * int64(min(x.to, y.to)-y.from)
		}
	}
	lo = 0
	for j := range p.right {
		y := &p.right[j]
		for lo < len(p.left) && p.left[lo].from <= y.from {
			lo++
		}
		for i := lo; i < len(p.left) && p.left[i].from < y.to; i++ {
			x := &p.left[i]
			dst[int(x.owner)*p.n+int(y.owner)] += x.value * y.value * int64(min(x.to, y.to)-x.from)
		}
	}
	restore(dst, p.n)
	return nil
}
