//go:build !arm64 || purego

package tritduo

func packTiles(dst []byte, a []int8, m int) bool         { return packGo(dst, a, m) }
func multiply(dst []int32, a []byte, b []int8, m, n int) { mulGo(dst, a, b, m, n) }
