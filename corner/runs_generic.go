//go:build !arm.6 || purego

package corner

const nativeVisits = false

func wordRun(dst *uint32, slots *WordSlot, first, list, at int, v, neg uint32) {
	panic("unreachable")
}
