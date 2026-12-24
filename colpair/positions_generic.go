//go:build !arm || !arm.6 || purego

package colpair

func positions(dst []int, src []int8) []int {
	return scalarPositions(dst, src)
}
