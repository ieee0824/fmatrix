//go:build !armprobe

package pascaltable

var binom = func() (c [64][64]uint64) {
	for n := range 64 {
		c[n][0], c[n][n] = 1, 1
		for k := 1; k < n; k++ {
			c[n][k] = c[n-1][k-1] + c[n-1][k]
		}
	}
	return
}()

func choose(n, k int) uint64 {
	if k < 0 || k > n {
		return 0
	}
	return binom[n][k]
}
