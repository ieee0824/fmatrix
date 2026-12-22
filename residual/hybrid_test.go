package residual

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestMixedOperands(t *testing.T) {
	rng := rand.New(rand.NewPCG(72, 497))
	for trial := range 125 {
		m, k, n := 1+rng.IntN(8), 1+rng.IntN(21), 1+rng.IntN(133)
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := range a {
			if i >= k && rng.IntN(5) > 0 {
				a[i] = a[i-k]
			} else {
				a[i] = float32(rng.IntN(9) - 4)
			}
		}
		terms := make([]uint32, k)
		bytes := 8 * k
		for h := range k {
			z := rng.IntN(n + 1)
			for _, j := range rng.Perm(n)[:z] {
				b[h*n+j] = float32(rng.IntN(7) + 1)
			}
			if z*2 >= n {
				terms[h] = uint32(n)
				bytes += n * 4
			} else {
				terms[h] = uint32(z)
				bytes += z * 8
			}
		}
		h, err := EncodeHybrid(b, k, n)
		if err != nil || !slices.Equal(terms, h.Weights()) || h.Bytes() != int64(bytes) {
			t.Fatal(err, bytes)
		}
		u := make([]float32, len(b))
		for i := range u {
			u[i] = 1
		}
		h.Unpack(u)
		if !slices.Equal(u, b) {
			t.Fatal("unpack B")
		}
		for _, penalty := range []uint32{0, 1, uint32(n), math.MaxUint32} {
			l, err := WeightedLeft(a, m, k, terms, penalty)
			if err != nil || !h.ProductGrid(l).Exact() {
				t.Fatal(err)
			}
			x := make([]float32, len(a))
			l.Unpack(x)
			if !slices.Equal(x, a) {
				t.Fatal("unpack A")
			}
			// Independently enumerate all direct/previous decisions.
			best := int64(math.MaxInt64)
			for z := 0; z < 1<<(m-1); z++ {
				var score int64
				for i := range m {
					link := i > 0 && z&(1<<(i-1)) != 0
					if link {
						score += int64(penalty)
					}
					for d, w := range terms {
						v := a[i*k+d]
						if link {
							v -= a[(i-1)*k+d]
						}
						if v != 0 {
							score += int64(w)
						}
					}
				}
				best = min(best, score)
			}
			if h.Products(l)+int64(penalty)*int64(l.Links()) != best {
				t.Fatal("nonoptimal cost")
			}
			c := make([]float32, m*n)
			for i := range c {
				c[i] = float32(math.NaN())
			}
			h.Mul(c, l)
			for i, v := range c {
				var want float32
				for j := range k {
					want += a[(i/n)*k+j] * b[j*n+i%n]
				}
				if v != want {
					t.Fatal("wrong mixed result", trial, n, i, v, want)
				}
			}
			if testing.AllocsPerRun(3, func() { h.Mul(c, l) }) != 0 {
				t.Fatal("allocated")
			}
		}
	}
}

func TestHybridTradeoff(t *testing.T) {
	a := []float32{1, 1, 1, 3, 0, 1, 1, 1, 0, 3}
	b := make([]float32, 5*8)
	for i := range b {
		if i%8 == 0 || i >= 24 {
			b[i] = 1
		}
	}
	h, err := EncodeHybrid(b, 5, 8)
	if err != nil || h.Values() != 19 {
		t.Fatal(err)
	}
	raw, _ := WeightedLeft(a, 2, 5, nil, 0)
	weighted, _ := WeightedLeft(a, 2, 5, h.Weights(), 0)
	if raw.Nonzeros() != 6 || weighted.Nonzeros() != 8 || h.Products(raw) != 27 || h.Products(weighted) != 22 {
		t.Fatal("missing decrease")
	}
	// Exact differencing would fail. Direct storage is still available.
	l, err := WeightedLeft([]float32{1, 1, 0x1p-30, 1}, 2, 2, nil, 0)
	if err != nil || l.Links() != 0 {
		t.Fatal("inexact link")
	}
}

func TestHybridValidation(t *testing.T) {
	for _, x := range []float32{float32(math.Inf(1)), float32(math.NaN()), math.Float32frombits(1 << 31)} {
		if _, err := EncodeHybrid([]float32{x}, 1, 1); err != ErrValue {
			t.Fatal(err)
		}
		if _, err := WeightedLeft([]float32{x}, 1, 1, nil, 0); err != ErrValue {
			t.Fatal(err)
		}
	}
	if _, err := EncodeHybrid(nil, 1, 1); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := WeightedLeft([]float32{1}, 1, 1, []uint32{0, 1}, 0); err != ErrShape {
		t.Fatal(err)
	}
	p, _ := EncodeHybrid([]float32{1}, 1, 1)
	l, _ := WeightedLeft([]float32{1, 1}, 1, 2, nil, 0)
	for _, bad := range []func(){func() { p.Unpack(nil) }, func() { l.Unpack(nil) }, func() { p.Products(l) }, func() { p.ProductGrid(l) }, func() { p.Mul(nil, l) }} {
		func() {
			defer func() {
				if recover() != ErrShape {
					t.Error("shape accepted")
				}
			}()
			bad()
		}()
	}
}

func TestHybridSigned(t *testing.T) {
	p := must(t, []float32{1, 2, 3, 4}, []float32{4, 3, 0, 0, 0, 2}, 2, 2, 3, Options{})
	f := forest{parent: []int32{-2, 0}, order: []uint32{1, 0}}
	a, b := []float32{1, 2, -1, -2}, []float32{4, 3, 0, 0, 0, 2}
	q := encode(a, b, 2, 2, 3, f, p.right.forest)
	h, _ := EncodeHybrid(b, 2, 3)
	c := make([]float32, 6)
	h.Mul(c, q.Left())
	if !slices.Equal(c, []float32{4, 3, 4, -4, -3, -4}) {
		t.Fatal(c)
	}
}
