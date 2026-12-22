//go:build benchcontrol

package residual

// BenchmarkShift exposes exactly the same row addition kernel for a
// sparse incidence baseline in the comparison binary.
func BenchmarkShift(dst, base []float32, x float32) {
	if len(dst) != len(base) {
		panic(ErrShape)
	}
	addScalar(dst, base, x)
}

// MulGeneric keeps the original scalar or wide loop in a benchmark
// binary for paired measurements of narrow right operands.
func (l Left) MulGeneric(c, b []float32, n int) {
	l.multiply(c, b, n, false)
}

// MulGeneric runs all updates through the original slice kernel,
// including when the width is below its vectorization threshold.
func (p *Baseline) MulGeneric(c, b, work []float32, n int) {
	if !size(p.k, n) || len(b) != p.k*n {
		panic(ErrShape)
	}
	p.apply(c, b, work, nil, n, false)
}
