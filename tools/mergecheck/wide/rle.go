package main

func transpose(x []int64, n int) []int64 {
	y := make([]int64, n*n)
	for i := range n {
		for j := range n {
			y[i*n+j] = x[j*n+i]
		}
	}
	return y
}

// Merge equal consecutive coefficients in the left operand. The other
// orientation is (B^T A^T)^T. Prefix sums are built once per product.
func runs(a, b []int64, n int) ([]int64, cost, uint64) {
	var c cost
	var nr uint64
	prefix := make([]int64, n*n)
	copy(prefix[:n], b[:n])
	for k := n; k < n*n; k++ {
		prefix[k] = prefix[k-n] + b[k]
		c.setup++
	}
	y := make([]int64, n*n)
	for i := range n {
		started := false
		for lo := 0; lo < n; {
			w := a[i*n+lo]
			hi := lo + 1
			for hi < n && a[i*n+hi] == w {
				hi++
			}
			if w != 0 {
				nr++
				for j := range n {
					v := prefix[(hi-1)*n+j]
					if lo > 0 {
						v -= prefix[(lo-1)*n+j]
						c.adds++
					}
					if w != 1 {
						v *= w
						c.muls++
					}
					if started {
						y[i*n+j] += v
						c.adds++
					} else {
						y[i*n+j] = v
					}
				}
				started = true
			}
			lo = hi
		}
	}
	return y, c, nr
}
