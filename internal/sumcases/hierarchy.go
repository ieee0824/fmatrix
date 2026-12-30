package sumcases

// HiddenHierarchy returns a matrix of order d^4. Each internal node
// shuffles its two axes independently. The caller receives only a flat,
// row-major integer array. Test sizes use disjoint ranges of odd primes.
func HiddenHierarchy(d int) []int64 { return hierarchyData(d, false, false) }

// SignedHierarchy has the same permutations and exact magnitudes as
// HiddenHierarchy. Signs can vary by leaf entry, transfer column and
// corrected position. They do not consume any permutation draws.
func SignedHierarchy(d int) []int64 { return hierarchyData(d, true, false) }

// SignedBranch returns the first 64-by-64 child of SignedHierarchy(8).
func SignedBranch() []int64 { return hierarchyData(8, true, true) }

func signedFixtureValue(tag, index int, value int64) int64 {
	z := uint32(0x9e3779b9) + uint32(3*index+tag+1)
	z = (z ^ (z >> 16)) * 0x7feb352d
	z = (z ^ (z >> 15)) * 0x846ca68b
	z ^= z >> 16
	if z>>31 != 0 {
		return -value
	}
	return value
}

func hierarchyData(d int, signed, branch bool) []int64 {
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
					tag, value := 0, v[w[j]]
					if pi[i] == j {
						tag, value = 1, e[w[j]]
					}
					if signed {
						value = signedFixtureValue(tag, (c+1)*8192+t*m+j, value)
					}
					x[i*m+j] = value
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
			index := ((c*2*d+t)*d+p)*d + q
			v := primes[k+index]
			if signed {
				v = signedFixtureValue(2, index, v)
			}
			if p != q {
				return 2 * v
			}
			return v
		})
		if branch {
			return branches[0]
		}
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
