package sumcases

// HiddenHierarchy returns a matrix of order d^4. Each internal node
// shuffles its two axes independently. The caller receives only a flat,
// row-major integer array. Test sizes use disjoint ranges of odd primes.
func HiddenHierarchy(d int) []int64 {
	if d != 6 && d != 8 {
		panic("sumcases: hierarchy order")
	}
	b := d * d
	k := 2 * b * (d - 1)
	primes := hierarchyPrimes(k + 4*b*b*d)
	seed := uint32(0x6d2b79f5)
	shuffle := func(n int) []int {
		a := make([]int, n)
		for i := range a {
			a[i] = i
		}
		for i := n - 1; i > 0; i-- {
			seed = 1664525*seed + 1013904223
			j := int(seed % uint32(i+1))
			a[i], a[j] = a[j], a[i]
		}
		return a
	}
	compose := func(s, c int, lower func(t, p, q int) int64) []int64 {
		n, m, off := s*s, s/2, c*(s-1)
		v, e := make([]int64, m), make([]int64, m)
		for j := range m {
			if c < 0 {
				v[j] = int64(2*j + 1)
				e[j] = int64(2*j + 4)
				continue
			}
			v[j] = 1
			if j != 0 {
				v[j] = primes[off+j-1]
			}
			e[j] = 2 * primes[off+m-1+j]
			if j == m-1 && m%2 == 1 {
				v[j] *= 2
				e[j] = 3 * primes[off+m-1+j]
			}
		}

		transfers := make([][]int64, 4*s)
		for t := range transfers {
			pi, w := shuffle(m), shuffle(m)
			x := make([]int64, m*m)
			for i := range m {
				for j := range m {
					x[i*m+j] = v[w[j]]
					if pi[i] == j {
						x[i*m+j] = e[w[j]]
					}
				}
			}
			transfers[t] = x
		}
		rows, cols := shuffle(n), shuffle(n)
		a := make([]int64, n*n)
		for u, x := range rows {
			i, p, g := x/s, x%s, x/s/m
			for z, y := range cols {
				j, q, h := y/s, y%s, y/s/m
				if g == h {
					a[u*n+z] = lower(i, p, q) * transfers[g*s+q][(i%m)*m+j%m]
				} else {
					a[u*n+z] = 2 * lower(s+j, p, q) * transfers[(2+h)*s+p][(j%m)*m+i%m]
				}
			}
		}
		return a
	}

	branches := make([][]int64, 2*b)
	for c := range branches {
		branches[c] = compose(d, c, func(t, p, q int) int64 {
			v := primes[k+(((c*2*d+t)*d+p)*d+q)]
			if p != q {
				return 2 * v
			}
			return v
		})
	}
	return compose(b, -1, func(t, p, q int) int64 { return branches[t][p*b+q] })
}
func hierarchyPrimes(want int) []int64 {
	const top = 2000000
	sieve := make([]bool, top+1)
	primes := make([]int64, 0, want)
	for i := 2; i <= top; i++ {
		if sieve[i] {
			continue
		}
		if i >= 67 {
			primes = append(primes, int64(i))
			if len(primes) == want {
				return primes
			}
		}
		if i <= top/i {
			for j := i * i; j <= top; j += i {
				sieve[j] = true
			}
		}
	}
	panic("sumcases: prime budget")
}
