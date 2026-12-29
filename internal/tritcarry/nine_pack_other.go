//go:build !arm64 || purego

package tritcarry

func packNine(dst, a []int8, m, k int) bool {
	return packNineGo(dst, a, m, k)
}
