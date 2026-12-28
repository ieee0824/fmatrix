//go:build !arm64 || purego

package tritduo

func packSigned(dst []byte, a []int8, m int) bool              { return packSignedGo(dst, a, m) }
func multiplySigned(dst []int32, a []byte, b []int8, m, n int) { mulSignedGo(dst, a, b, m, n) }
