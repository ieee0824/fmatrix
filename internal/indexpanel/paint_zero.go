//go:build !armprobe || (paintprobe && zerofastprobe)

package indexpanel

// MulZero4 computes the same product as Mul4, using the ARMv6 scan
// where available. It keeps the original selectors and rebuilds the
// same four-lane dictionary on each call.
func (p *PaintPlan) MulZero4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst)%4 != 0 || len(dst)/4 != p.m ||
		len(b) != 4*p.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.nativePaintZero(dst, b, w) {
		return nil
	}
	return p.MulGo4(dst, b, w)
}
