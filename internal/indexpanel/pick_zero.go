//go:build !armprobe || (paintprobe && zerofastprobe)

package indexpanel

// ZeroWorkLen4 is the number of uint32 scratch words used by MulZero4.
// The scan uses the four signed bytes of each right column directly.
func (*PickPlan) ZeroWorkLen4() int { return 0 }

// MulZero4 keeps the same row order and exact int32 results as Mul4.
// The ARM1176 scan handles complete groups. The portable path handles
// tails, other packed field widths, unaligned input, and other builds.
func (p *PickPlan) MulZero4(dst []int32, b []int8, _ []uint32) error {
	if !p.fitsPick(dst, b) {
		return ErrShape
	}
	if n := p.pickZeroRows(dst, b); n < p.m {
		p.pickGo(dst, b, n)
	}
	return nil
}
