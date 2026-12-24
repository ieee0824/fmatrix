//go:build !arm || !arm.6 || purego

package blockdot

func product(a *Matrix, dst []int32, work []uint32, skip bool) {
	portable(a, dst, work, skip)
}

func indexProduct(a *Indexed, dst []int32, buf []uint32) {
	portableIndex(a, dst, buf)
}
