package matrixcases

import "fmt"

// ParityDrift is full column rank even though most coordinate changes
// are either a shared increment or zero. Offsets separate row values.
// There is no need to pass a row label to the compiler.
func ParityDrift(n int) Matrix {
	if n < 2 || n > 4096 {
		panic("fixture dimensions")
	}
	m := 2*n + 7
	a := make([]int64, m*n)
	for i := range m {
		base := int64(i+1) * int64(4*n+8)
		for j := 1; j <= n; j++ {
			v := base
			switch {
			case i < n:
				v += int64(j)
			case i == n:
				v += int64(j % 2)
			case i == n+j:
				v++
			}
			a[i*n+j-1] = v
		}
	}
	return Matrix{Name: fmt.Sprintf("parity-%d", n), Family: "parity", M: m, K: n, A: a}
}
