package main

// Mirror only. Keep a direct suffix recurrence for testing the formula,
// including cut positions between blocks of different largest columns.
func reverseOnly(m []int) int {
	d := make([]int, len(m)+1)
	for t := len(m) - 1; t > 0; t-- {
		d[t] = 1 + d[t+1]
		for p := 1; p < t; p++ {
			u, both := m[t]^m[p], m[t]&m[p]
			for j := 1; j <= p && t+j < len(m); j++ {
				if m[t+j]^m[p-j] != u || m[t+j]&m[p-j] != both {
					break
				}
				d[t] = min(d[t], 1+d[t+j+1])
			}
		}
	}
	return d[1]
}

func binomial(n, k int) int {
	z := 1
	for j := 1; j <= k; j++ {
		z = z * (n + 1 - j) / j
	}
	return z
}

func reversePrediction(a, q int) int {
	if a == 1 {
		return q
	}
	f := func(u, v int) int {
		z := binomial(u+v-1, v-1)
		for j := 1; j <= u; j += 2 {
			z += binomial(u-j+v-1, v-1)
		}
		return z
	}
	z := a
	for i := 1; i < q; i++ {
		if i < a {
			z += f(a-1-i, i+1)
			continue
		}
		z++
		for v := 1; v < a; v++ {
			z += f(i-a, v)
		}
	}
	return z
}
