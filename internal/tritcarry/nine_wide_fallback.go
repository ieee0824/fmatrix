//go:build !arm64 || purego

package tritcarry

func wideNine(dst []int32, z, w []int8, m, k int) bool {
	return false
}
