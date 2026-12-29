//go:build !arm64 || purego

package tritcarry

func streamFive(dst []int32, z, b []int8, m, k, n, rows int, code WideCode) bool {
	return false
}
