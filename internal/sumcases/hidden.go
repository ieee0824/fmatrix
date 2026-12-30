package sumcases

import "math/rand/v2"

// HiddenRandom builds a single level with two independent permutations
// and h corrected positions per row and per column of every transfer.
// No prime encoding, original coordinates or hints go to the compiler.
// With an input of magnitude at most one all absolute row sums fit
// under 2^53, including at order 4096.
func HiddenRandom(b, h int, seed uint64) []int64 {
	m, n := b/2, b*b
	if b < 6 || b > 64 || b%2 != 0 || h < 1 || 2*h >= m {
		panic("hidden random bounds")
	}
	rng := rand.New(rand.NewPCG(134, seed))
	value := func() int64 { return 2 + rng.Int64N(999999) }
	d := make([]int64, 2*b*n)
	for i := range d {
		d[i] = value()
	}
	t := make([]int64, 4*b*m*m)
	for w := range 4 * b {
		pi, j0 := rng.Perm(m), rng.IntN(m)
		for j := range m {
			v := value()
			if j == j0 {
				v = 1
			}
			for i := range m {
				z := v
				if (j+m-pi[i])%m < h {
					z += value()
				}
				t[(w*m+i)*m+j] = z
			}
		}
	}
	rows, cols := rng.Perm(n), rng.Perm(n)
	a := make([]int64, n*n)
	for r, x := range rows {
		i, p, g := x/b, x%b, x/b/m
		for c, y := range cols {
			j, q, k := y/b, y%b, y/b/m
			if g == k {
				a[r*n+c] = d[(i*b+p)*b+q] * t[((g*b+q)*m+i%m)*m+j%m]
			} else {
				a[r*n+c] = d[((b+j)*b+p)*b+q] * t[(((2+k)*b+p)*m+j%m)*m+i%m]
			}
		}
	}
	return a
}

// RotateParity deliberately breaks shared column order within rows.
// The multiset of the entries in each row and every entry modulo two
// are unchanged. It never modifies any other matrix.
func RotateParity(a []int64, n int) {
	if n <= 0 || len(a)/n != n || len(a)%n != 0 {
		panic("rotate shape")
	}
	ids := make([]int, 0, n)
	tmp := make([]int64, n)
	for i := range n {
		r := a[i*n:][:n]
		copy(tmp, r)
		for bit := range int64(2) {
			ids = ids[:0]
			for j, z := range r {
				if z&1 == bit {
					ids = append(ids, j)
				}
			}
			if len(ids) < 2 {
				continue
			}
			offset := 1 + (17*i)%(len(ids)-1)
			for k, j := range ids {
				r[j] = tmp[ids[(k+offset)%len(ids)]]
			}
		}
	}
}
