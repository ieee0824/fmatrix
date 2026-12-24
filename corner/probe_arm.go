//go:build armprobe && arm.6

package corner

// These matched controls exist only in the experimental guest.
func (p *WordSwitchPlan) MulSubtract(dst []int64, work []WordSlot) error {
	return p.multiply(dst, work, wordSubtract)
}
func (p *WordSwitchPlan) MulAccumulate(dst []int64, work []WordSlot) error {
	return p.multiply(dst, work, wordAccumulate)
}

// PrepareUnpackedSwitches keeps a second word for active moments,
// without changing any scales, shifts, or live-list choices.
func PrepareUnpackedSwitches(a, b *Matrix) (*ScaledSwitchPlan, error) {
	return prepareScaled(a, b, false)
}

func (p *ScaledSwitchPlan) MulGo(dst []int64, work []ScaledSlot) error {
	return p.multiply(dst, work, false, false)
}

func (p *ScaledSwitchPlan) MulRuns(dst []int64, work []ScaledSlot) error {
	return p.multiply(dst, work, true, false)
}

func (p *WordSwitchPlan) MulRuns(dst []int64, work []WordSlot) error {
	return p.multiply(dst, work, wordNative)
}
