//go:build armprobe && arm.6

package corner

// These matched controls exist only in the experimental guest.
func (p *WordSwitchPlan) MulSubtract(dst []int64, work []WordSlot) error {
	return p.multiply(dst, work, wordSubtract)
}
func (p *WordSwitchPlan) MulAccumulate(dst []int64, work []WordSlot) error {
	return p.multiply(dst, work, wordAccumulate)
}
