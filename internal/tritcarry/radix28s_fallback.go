//go:build !arm64 || purego

package tritcarry

func stream28S(dst []int32, z, b []int8, m, k, n, rows int, table bool) bool {
	return false
}
