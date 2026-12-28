//go:build !arm64 || purego

package tritright

func pack(dst, b []int8, k, n int) {
	for t := 0; t < k; t += 8 {
		for r := range 8 {
			for j, v := range b[(t+r)*n : (t+r+1)*n] {
				dst[t*n+8*j+r] = v
			}
		}
	}
}
