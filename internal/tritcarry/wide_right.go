package tritcarry

import "fmatrix/internal/tritright"

func wideRight(dst, b []int8, k, n int) bool {
	return tritright.Pack(dst, b, k, n)
}
