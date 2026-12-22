//go:build !arm64 || purego

package lowbit

func (s *ScaledLeft) nativeScaled(dst []float32, data, x []int8, sums []int32, scales []float32) int {
	return 0
}
