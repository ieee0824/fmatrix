//go:build armprobe

package pascaltable

// The bare-metal loader deliberately skips Go package initialization.
// Use only the arguments and local state, never an init-time lookup.
// For the timed n<=22 the intermediate fits even a signed ARM word.
func choose(n, k int) uint64 {
	if k < 0 || k > n {
		return 0
	}
	k = min(k, n-k)
	if n <= 22 {
		x := 1
		for i := 1; i <= k; i++ {
			x = x * (n + 1 - i) / i
		}
		return uint64(x)
	}
	// Keep the package contract for larger figures in host cross-checks.
	var c [32]uint64
	c[0] = 1
	for i := 1; i <= n; i++ {
		for j := min(i, k); j > 0; j-- {
			c[j] += c[j-1]
		}
	}
	return c[k]
}
