package factorgrid

import (
	"math"
	"math/big"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func verifyIntegerFactors(t *testing.T, a []int64, m, n int) *Factorization {
	t.Helper()
	f, err := Factor(a, m, n)
	if err != nil {
		t.Fatal(err)
	}
	var x, b big.Int
	for i, row := range f.Row {
		for j, col := range f.Col {
			x.SetUint64(f.Left[i].Magnitude)
			b.SetUint64(f.Right[j].Magnitude)
			x.Mul(&x, &b)
			if f.Left[i].Negative != f.Right[j].Negative {
				x.Neg(&x)
			}
			r, c := row, col
			for k := len(f.Axes) - 1; k >= 0; k-- {
				g := f.Axes[k]
				b.SetUint64(f.Tables[k][(r%g.Rows)*g.Cols+c%g.Cols])
				x.Mul(&x, &b)
				r /= g.Rows
				c /= g.Cols
			}
			if r+c != 0 || !x.IsInt64() || x.Int64() != a[i*n+j] {
				t.Fatal("rebuild", i, j, &x, a[i*n+j])
			}
		}
	}
	for k, g := range f.Axes {
		table := f.Tables[k]
		for i := range g.Rows {
			v := uint64(0)
			for j := range g.Cols {
				v = gcd(v, table[i*g.Cols+j])
			}
			if v != 1 {
				t.Fatal("nonprimitive row")
			}
		}
		for j := range g.Cols {
			v := uint64(0)
			for i := range g.Rows {
				v = gcd(v, table[i*g.Cols+j])
			}
			if v != 1 {
				t.Fatal("nonprimitive column")
			}
		}
	}
	return f
}

func TestStrict(t *testing.T) {
	a := []int64{math.MinInt64, -3, math.MinInt64, -1}
	f := verifyIntegerFactors(t, a, 2, 2)
	if f.Right[0].Magnitude != 1<<63 || f.Right[0].Negative {
		t.Fatal("large positive scale")
	}
	rng := rand.New(rand.NewPCG(198, 22))
	for z := range 32 {
		a, m, n := planted(rng, []Axis{{2, 3}, {3, 2}, {5, 2}}, z%6, z%2)
		// Arbitrary physical column scales may change the core
		// obtained by row-first GCDs, but not the scaled axes.
		if f := verifyIntegerFactors(t, a, m, n); len(f.Block) != 3 {
			t.Fatal(f.Block)
		}
		for j := range a {
			a[j] /= int64(j%n%7 + 1)
		}
		if f := verifyIntegerFactors(t, a, m, n); len(f.Axes) != 3 {
			t.Fatal(f.Axes)
		}
	}
	verifyIntegerFactors(t, []int64{2, -3, 4, -6}, 2, 2)
}

// T = [[1,1],[1,2]], A = (T tensor T) diag(2,2,2,1).
// Removing row scales first can turn a formerly separable column
// weight into a two-digit interaction. The strict result describes
// this specific core, not an optimum over alternative exterior scales.
func TestExteriorOrder(t *testing.T) {
	a := []int64{2, 2, 2, 1, 2, 4, 2, 2, 2, 2, 4, 2, 2, 4, 4, 4}
	if f := verifyIntegerFactors(t, a, 4, 4); len(f.Axes) != 1 || len(f.Block) != 2 {
		t.Fatal(f.Axes)
	}
	b := make([]int64, len(a))
	for i := range 4 {
		for j := range 4 {
			b[j*4+i] = a[i*4+j]
		}
	}
	if f := verifyIntegerFactors(t, b, 4, 4); len(f.Axes) != 2 || len(f.Block) != 2 {
		t.Fatal(f.Axes)
	}
}

func gaugeCube(k int, f func(int) int) []int64 {
	n := 1 << k
	b := make([]int64, n*n)
	for x := range n {
		for y := range n {
			b[x*n+y] = 1 << (bits.OnesCount(uint(x^y)) + f(y) - f(x))
		}
	}
	return b
}
func TestIsolated(t *testing.T) {
	rng := rand.New(rand.NewPCG(198, 4))
	for k := 1; k <= 3; k++ {
		n := 1 << k
		for mask := range 1 << n {
			raw := gaugeCube(k, func(i int) int { return mask >> i & 1 })
			a := make([]int64, n*n)
			rr, cc := rng.Perm(n), rng.Perm(n)
			for x, i := range rr {
				for y, j := range cc {
					a[x*n+y] = raw[i*n+j] * int64((x+1)*(y+2))
				}
			}
			checkComponents(t, a, n)
		}
	}
	// Axes 0 and 2 belong together. Axis 1 is free.
	f := checkComponents(t, gaugeCube(3, func(i int) int { return i & (i >> 2) & 1 }), 8)
	if len(f.Axes) != 2 {
		t.Fatal(f)
	}
}
func checkComponents(t *testing.T, a []int64, n int) *Factorization {
	t.Helper()
	f := verifyIntegerFactors(t, a, n, n)
	p, err := Compile(a, n, n)
	if err != nil || len(f.Block) != len(p.stages) {
		t.Fatal(err)
	}
	for i, s := range p.stages {
		isolated, constant := true, true
		for j, b := range f.Block {
			if i != j && b == f.Block[i] {
				isolated = false
			}
		}
		l := s.Rows * s.Cols
		for j := l; j < len(s.coeff); j += l {
			if !slices.Equal(s.coeff[:l], s.coeff[j:j+l]) {
				constant = false
				break
			}
		}
		if isolated != constant {
			t.Fatal("component mismatch", i, f.Block, s)
		}
	}
	return f
}
