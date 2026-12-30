package rowsum

import (
	"fmatrix/rowtrie"
	"math/bits"
	"math/rand/v2"
	"testing"
)

func blocksCost(n, b int) int {
	t, h := n/b, n%b
	v := (b-h)*t*(t+1)/2 + h*(t+1)*(t+2)/2 - 2*b + (b-1)*n
	if b == 1 {
		v--
	}
	return v
}

// Permute both dimensions, vary the alphabet, and independently check
// all four addition counts wherever the exhaustive plan fits.
func TestMissing(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 439))
	for _, n := range []int{3, 4, 5, 6, 7, 8, 9, 10, 12, 16, 31, 64, 127, 256} {
		for _, r := range []int{0, 1, n / 2, n} {
			rows, cols := rng.Perm(n), rng.Perm(n)
			a := make([]int8, n*n)
			f := make([]int, n+1)
			for i := range n {
				for j := range n {
					a[rows[i]*n+cols[j]] = 1
					if i == j {
						var x int8
						if i < r {
							x = 2 + int8(i%95)
						}
						a[rows[i]*n+cols[j]] = x
					}
				}
			}
			prefix := n*(n+1)/2 - 3 + r
			bmin := prefix
			for b := 1; b <= n; b++ {
				bmin = min(bmin, blocksCost(n, b)+r)
			}
			// A tree minimizes the sum of internal subtree sizes, minus
			// one root correction and one correction for each zero diagonal.
			for i := 2; i <= n; i++ {
				f[i] = i + f[i-1]
				for j := 1; j < i; j++ {
					f[i] = min(f[i], i+f[j]+f[i-j])
				}
			}
			h := bits.Len(uint(n - 1))
			tree := n*h + n - (1 << h) - 2 + r
			if tree != f[n]-2+r {
				t.Fatal(n, tree, f[n])
			}
			l, err := rowtrie.Optimize(a, n, n, rowtrie.Options{})
			if err != nil || int(l.Additions) != bmin {
				t.Fatal(n, r, l, bmin, err)
			}
			if n <= 10 {
				v, err := rowtrie.OptimizeFree(a, n, n, rowtrie.Options{}, 1<<n)
				if err != nil || int(v.Additions) != bmin {
					t.Fatal(n, r, v, bmin, err)
				}
			}
			fixed, err := rowtrie.Optimize(a, n, n, rowtrie.Options{PerBlock: uint32(n*n + 1)})
			if err != nil || len(fixed.Blocks) != 1 || int(fixed.Additions) != prefix {
				t.Fatal(n, r, fixed, prefix, err)
			}
			v := product(t, a, n, n, Options{}, rng)
			if v.Additions != 3*n-6+r || !v.Optimal() || v.Omissions != 1 || v.Additions > tree || tree > bmin || bmin > prefix {
				t.Fatal(n, r, v, tree, bmin, prefix)
			}
		}
	}
}
