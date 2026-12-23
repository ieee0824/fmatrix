//go:build !arm.6 || purego

package corner

const nativeVisits = false

func wordRun(dst *uint32, slots *WordSlot, first, list, at int, v, neg uint32) {
	panic("unreachable")
}

func halfRun(dst *uint32, slots *ScaledSlot, first, at int, pair uint32) {
	panic("unreachable")
}

func scaleRun(dst *uint32, slots *ScaledSlot, first, at int, v, neg uint32) {
	panic("unreachable")
}

func liftRuns(dst []int64, z []uint32, n int, bias uint32)   { panic("unreachable") }
func (p *ScaledSwitchPlan) liftRuns(dst []int64, z []uint32) { panic("unreachable") }

func liftPart(dst, prev *int64, z *uint32, n int, cut uint32, initial int64) {
	panic("unreachable")
}
