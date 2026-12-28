//go:build !arm64 || purego

package tritspan

func pack(dst, a []int8, m, k int) bool { return packGo(dst, a, m, k) }

func mul(dst []int32, a, b, w []int8, m, k int) { mulGo(dst, a, b, w, m, k) }

func mulPair(dst []int32, a, b, w []int8, m, k int) { mulGo(dst, a, b, w, m, k) }
