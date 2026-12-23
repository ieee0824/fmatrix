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
