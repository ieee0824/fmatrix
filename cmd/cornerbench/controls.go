package main

func as64(src []int32) []float64 {
	dst := make([]float64, len(src))
	for i, x := range src {
		dst[i] = float64(x)
	}
	return dst
}

// A group of height h is pretransposed to k by h. Its leading
// dimension is h, which can be smaller in the final group.
func panels(a []int32, m, k, step int) []float64 {
	dst := make([]float64, len(a))
	for i := 0; i < m; i += step {
		h := min(step, m-i)
		for t := 0; t < k; t++ {
			for j := 0; j < h; j++ {
				dst[i*k+t*h+j] = float64(a[(i+j)*k+t])
			}
		}
	}
	return dst
}

// Set by the Accelerate build. step zero uses ordinary row-major A.
var dgemm func(c, a, b []float64, m, k, n, step int) func(int)
