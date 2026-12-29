package factorgrid

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestParityRecovered(t *testing.T) {
	r := rand.New(rand.NewPCG(207, 67))
	count := 0
	for k := 1; k <= 8; k++ {
		n := 1 << k
		for _, q := range []int64{2, 3, 4, 13} {
			for _, z := range []int{0, 1, 2} {
				m, w := n+z, n+z*z
				rows, cols := r.Perm(n), r.Perm(n)
				a := make([]int64, m*w)
				for i := range m {
					for j := range w {
						x, y := rows[i%n], cols[j%n]
						if z == 2 {
							x, y = y, x
						}
						a[i*w+j] = int64([]int{2, -3, 7}[i%3]*[]int{-5, 2, 1, 4}[j%4]) * parityEntry(x, y, q)
					}
				}
				for method := AxisByAxis; method <= EndOverlap; method++ {
					p, err := CompileParity(a, m, w, method)
					if err != nil {
						t.Fatal(k, q, z, method, err)
					}
					clearCopy := append([]int64(nil), a...)
					clear(a)
					if p.WorkLen() != n || p.Base() != uint64(q) || p.RetainedBytes() == 0 {
						t.Fatal("shape", k, q, method)
					}
					mul := m + w
					if q != 2 {
						mul += k * n / 2
					}
					add := []int{k * n, k*n - (k/2)*n/4, (3*k + 1) * n / 4, (3*k + 1) * n / 4, (3*k + 1) * n / 4}[method]
					s, u := p.Stats(), p.TransposeStats()
					if s.Multiplies != mul || s.Additions != add+w-n || u.Multiplies != mul || u.Additions != add+m-n || s.Factors != k || s.Coefficients != 1 {
						t.Fatal("work", k, q, method, s, u)
					}
					checkArithmetic(t, clearCopy, m, w, r, p)
					copy(a, clearCopy)
					count++
				}
			}
		}
	}
	t.Log("shuffled integer programs", count)
}

func TestParityBoundary(t *testing.T) {
	if _, err := CompileParity(nil, 2, 2, Overlap); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := CompileParity([]int64{1, 0, 1, 1}, 2, 2, Overlap); err != ErrSign {
		t.Fatal(err)
	}
	if _, err := CompileParity([]int64{1}, 1, 1, ParityMethod(99)); err != ErrMethod {
		t.Fatal(err)
	}
	for _, a := range [][]int64{
		{1}, {1, 1, 1, 1}, {1, 2, 2, 1},
		{1, 2, 2, 1, 1, 2, 2, 1, 1},
		{1, 2, 2, 4, 1, 1, 2, 2, 1, 2, 1, 2, 1, 1, 1, 1},
	} {
		n := 1
		for n*n < len(a) {
			n++
		}
		if _, err := CompileParity(a, n, n, Overlap); err != ErrParity {
			t.Fatal("missed rejection", a, err)
		}
	}
	a := []int64{1, math.MinInt64, 1, -1}
	p, err := CompileParity(a, 2, 2, Overlap)
	if err != nil || p.Base() != 1<<63 {
		t.Fatal(err)
	}
	checkArithmetic(t, a, 2, 2, rand.New(rand.NewPCG(207, 71)), p)
	v, w := []int64{1, 1}, make([]int64, p.WorkLen())
	if z := testing.AllocsPerRun(100, func() {
		if p.Mul(v, v, 1, w) != nil || p.MulTranspose(v, v, 1, w) != nil {
			panic("run")
		}
	}); z != 0 {
		t.Fatal(z)
	}

	b := make([]int64, 16*16)
	for i := range 16 {
		for j := range 16 {
			b[i*16+j] = parityEntry(i, j, 2)
		}
	}
	for i, x := range b {
		b[i] = x + 17
		if _, err := CompileParity(b, 16, 16, Overlap); err != ErrParity {
			t.Fatal(i, err)
		}
		b[i] = x
	}
}

func TestParityExterior(t *testing.T) {
	// For supplied axes and Q=2, independently check every entry of
	// the quotient. A positive integral rank-one quotient has integral
	// exterior factors. Both choices of origin must be considered.
	accepted, rejected := 0, 0
	for m := range 256 {
		for e := -1; e <= 0; e++ {
			a := make([]int64, 16)
			possible, forward, back := true, true, true
			for x := range 4 {
				for y := range 4 {
					z := parityEntry(x, y, 2) << ((m >> x & 1) + (m >> (4 + y) & 1))
					if e < 0 {
						if z%2 != 0 {
							possible = false
						}
						z /= 2
					}
					a[4*x+y] = z
					forward = forward && z%parityEntry(x, y, 2) == 0
					back = back && z%parityEntry(y, x, 2) == 0
				}
			}
			if !possible {
				continue
			}
			p, err := CompileParity(a, 4, 4, Overlap)
			if forward || back {
				if err != nil {
					t.Fatal(m, e, err)
				}
				checkArithmetic(t, a, 4, 4, rand.New(rand.NewPCG(207, uint64(m+1))), p)
				accepted++
			} else {
				if err != ErrParity {
					t.Fatal(m, e, "accepted fractional quotient")
				}
				rejected++
			}
		}
	}
	if accepted == 0 || rejected == 0 {
		t.Fatal(accepted, rejected)
	}
	t.Log("integer endpoints", accepted, "rational only", rejected)
}
