//go:build !arm64 || purego

package tritvector

func pack(dst []byte, a []int8, m int) bool         { return packGo(dst, a, m) }
func mul(dst []int32, data []byte, b []int8, m int) { mulGo(dst, data, b, m) }
