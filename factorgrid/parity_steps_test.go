package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func parityEntry(x, y int, q int64) int64 {
	e := (bits.OnesCount(uint(x^y)) + (bits.OnesCount(uint(y)) & 1) - (bits.OnesCount(uint(x)) & 1)) / 2
	v := int64(1)
	for range e {
		v *= q
	}
	return v
}

func parityProduct(x []int64, q int64) []int64 {
	y := make([]int64, len(x))
	for i := range y {
		for j, z := range x {
			y[i] += z * parityEntry(i, j, q)
		}
	}
	return y
}

// Build the odd vertices directly from the basis masks. No use of
// the coordinate recovery or endpoint permutation used by CompileParity.
func TestParitySteps(t *testing.T) {
	r := rand.New(rand.NewPCG(206, 61))
	basis := 0
	for k := 1; k <= 10; k++ {
		n, h := 1<<k, 1<<(k-1)
		for _, q := range []int64{2, 3, 4, 11} {
			verts := make([]int, h)
			for i := range verts {
				verts[i] = 1 ^ i ^ (i << 1)
			}
			check := func(x, want []int64) {
				t.Helper()
				a, b := make([]int64, h), make([]int64, h)
				for method, f := range []func([]int64, []int64, int64){singleParity, pairedParity, overlapParity, fusedParity, endParity} {
					for i, j := range verts {
						a[i], b[i] = x[j], x[j^1]
					}
					f(a, b, q-1)
					z := make([]int64, n)
					edge := h
					if ParityMethod(method) == DisjointPairs {
						edge = 1
					}
					hi, lo := a, b
					if ParityMethod(method).overlap() && k%2 == 1 {
						hi, lo = b, a
					}
					for i, j := range verts {
						z[j], z[j^edge] = hi[i], lo[i]
					}
					if !slices.Equal(z, want) {
						t.Fatal("parity stages", k, q, method)
					}
				}
			}
			x := make([]int64, n)
			if k <= 7 {
				w := make([]int64, n)
				for j := range n {
					x[j] = 1
					for i := range n {
						w[i] = parityEntry(i, j, q)
					}
					check(x, w)
					x[j] = 0
					basis++
				}
			}
			for j := range x {
				x[j] = int64(r.Uint64())
			}
			check(x, parityProduct(x, q))
		}
	}
	t.Log("basis vectors across four bases", basis)
}
