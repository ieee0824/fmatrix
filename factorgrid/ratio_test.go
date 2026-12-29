package factorgrid

import (
	"errors"
	"math"
	"math/big"
	"math/rand/v2"
	"testing"
)

func TestWideComparison(t *testing.T) {
	rng := rand.New(rand.NewPCG(186, 39))
	one := func(n uint64) *big.Int { return new(big.Int).SetUint64(n) }
	multiply := func(a, b, c, d uint64) *big.Int {
		f := one(a)
		return f.Mul(f, one(b)).Mul(f, one(c)).Mul(f, one(d))
	}
	for i := range 20000 {
		gen := func() uint64 {
			if i < 64 {
				return math.MaxUint64 - rng.Uint64N(100)
			}
			return (rng.Uint64() >> (i % 64)) | 1
		}
		a, b, c, d := gen(), gen(), gen(), gen()
		got := product(a, b, c, d)
		z := multiply(a, b, c, d)
		for _, word := range got {
			if word != z.Uint64() {
				t.Fatal("truncated", a, b, c, d)
			}
			z.Rsh(z, 64)
		}
		if z.Sign() != 0 {
			t.Fatal("unexpected width")
		}
		f, g, h, k := fraction{a, b}, fraction{c, d}, fraction{gen(), gen()}, fraction{gen(), gen()}
		if i%10 == 0 {
			h, k = g, f
		}
		want := multiply(f.p, g.p, h.q, k.q).Cmp(multiply(h.p, k.p, f.q, g.q))
		if compare(f, g, h, k) != want || compare(h, k, f, g) != -want {
			t.Fatal("cross product", i)
		}
	}
}
func TestSource(t *testing.T) {
	if _, err := source(nil, math.MaxInt, math.MaxInt); !errors.Is(err, ErrShape) {
		t.Fatal(err)
	}
	for _, a := range [][]int64{{1, 2, 3, 0}, {-1, 2, 3, 4}} {
		if _, err := source(a, 2, 2); !errors.Is(err, ErrSign) {
			t.Fatal(err)
		}
	}
	v, err := source([]int64{math.MinInt64, 2, math.MaxInt64, -2, -1, 2}, 3, 2)
	if err != nil || v.at(0, 0) != 1<<63 || v.transpose().at(1, 2) != 2 {
		t.Fatal(err)
	}
	r := v.order()
	if len(r) != 2 || r[0].row != 1 || r[1].row != 2 {
		t.Fatal(r)
	}
}
