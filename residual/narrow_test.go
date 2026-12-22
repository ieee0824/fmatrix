package residual

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Pad the same operand to exercise the longer loop and compare every
// lane, including a right operand that does not have an exact grid.
func TestNarrowVersusWide(t *testing.T) {
	rng := rand.New(rand.NewPCG(420, 522))
	const pad = 23
	for trial := range 72 {
		m, k := 1+rng.IntN(83), 1+rng.IntN(37)
		a := make([]float32, m*k)
		for i := range a {
			a[i] = float32(rng.IntN(9) - 4)
			if i >= k && rng.IntN(3) > 0 {
				a[i] = a[i-k]
			}
		}
		f := forest{parent: make([]int32, m)}
		for pos, i := range rng.Perm(m) {
			if pos > 0 && rng.IntN(4) > 0 {
				f.parent[i] = int32(f.order[rng.IntN(pos)]+1) * int32(2*rng.IntN(2)-1)
			}
			f.order = append(f.order, uint32(i))
		}
		l := Left{m, k, compress(a, m, k, f, false)}
		p, err := EncodeBaseline(a, m, k)
		if err != nil {
			t.Fatal(err)
		}
		nb := make([]float32, k*pad)
		for i := range nb {
			nb[i] = rng.Float32()*2 - 1
		}
		work := make([]float32, pad)
		temp := make([]float32, m*pad)
		for _, run := range []func([]float32, []float32, int){l.Mul, func(c, b []float32, n int) { p.Mul(c, b, work[:n], n) }} {
			run(temp, nb, pad)
			for n := 1; n <= 5; n++ {
				b := make([]float32, k*n)
				for t := range k {
					copy(b[t*n:(t+1)*n], nb[t*pad:t*pad+n])
				}
				c := make([]float32, m*n+2)
				c[0], c[len(c)-1] = -3, 7
				run(c[1:len(c)-1], b, n)
				if c[0] != -3 || c[len(c)-1] != 7 {
					t.Fatal("guard")
				}
				for i := range m {
					if !slices.Equal(c[i*n+1:(i+1)*n+1], temp[i*pad:i*pad+n]) {
						t.Fatal(trial, i, n, c[i*n+1:(i+1)*n+1], temp[i*pad:i*pad+n])
					}
				}
			}
		}
	}
}
