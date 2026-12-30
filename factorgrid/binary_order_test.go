package factorgrid

import (
	"math/big"
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestDividesPair(t *testing.T) {
	rng := rand.New(rand.NewPCG(215, 101))
	var x, y, z big.Int
	for i := range 2000 {
		a, b, c, d := rng.Uint64()|1, rng.Uint64()|1, rng.Uint64()|1, rng.Uint64()|1
		switch i % 4 {
		case 0:
			c, d = b, a
		case 1:
			a, b, c, d = 1, 1<<63, 1<<40, 1<<25
		case 2:
			a, b, c, d = a>>32|1, 7, (a>>32|1)*9, 14
		}
		x.SetUint64(a)
		y.SetUint64(b)
		x.Mul(&x, &y)
		z.SetUint64(c)
		y.SetUint64(d)
		z.Mul(&z, &y)
		if dividesPair(a, b, c, d) != (z.Rem(&z, &x).Sign() == 0) {
			t.Fatal(a, b, c, d)
		}
	}
}

// The powers for 2 and 3 agree on the minimizing endpoint except
// on the bits set in misaligned. f,g are arbitrary Boolean functions.
func twoPrimes(misaligned int, f, g []int) []int64 {
	n := len(f)
	a := make([]int64, n*n)
	for i := range n {
		for j := range n {
			u := bits.OnesCount(uint(i^j)) + f[j] - f[i]
			r := i ^ misaligned
			v := bits.OnesCount(uint(r^j)) + g[j] - g[r]
			z := int64(1) << u
			for range v {
				z *= 3
			}
			a[i*n+j] = z
		}
	}
	return a
}
func TestBinaryOrders(t *testing.T) {
	rng := rand.New(rand.NewPCG(215, 103))
	cases, fallback, free := 0, 0, 0
	for k := 2; k <= 7; k++ {
		n := 1 << k
		f, g := make([]int, n), make([]int, n)
		for r := 0; r <= k; r++ {
			for i := range f {
				f[i], g[i] = rng.IntN(2), rng.IntN(2)
			}
			a := twoPrimes(1<<r-1, f, g)
			l, err := Analyze(a, n, n)
			if err != nil || len(l.Axes) != k {
				t.Fatal(k, err)
			}
			v, _ := source(a, n, n)
			_, d := strip(v, l)
			order, ok := binaryOrder(d, l)
			if !ok {
				fallback++
			} else if order == nil {
				free++
			}
			if r <= 1 && !ok || r == 0 && order != nil {
				t.Fatal("missed shortcut")
			}
			_, best := choose(d, l, StorageFirst, n)
			p, err := CompilePlanned(a, n, n, StorageFirst)
			if err != nil {
				t.Fatal(err)
			}
			s := p.Stats()
			if uint64(8*s.Coefficients+s.IndexBytes) != best.bytes {
				t.Fatal(k, r, order, best, s)
			}
			checkArithmetic(t, a, n, n, rng, p)
			if k <= 4 {
				cases += checkPlan(t, a, n, n, rng)
			}
		}
	}
	if fallback == 0 || free == 0 {
		t.Fatal("untested branches")
	}
	t.Log("orders", cases, "fallback cases", fallback, "natural orders", free)
}

func TestSinglePivot(t *testing.T) {
	f := []int{0, 0, 0, 0, 0, 0, 0, 1}
	a := twoPrimes(4, f, f)
	v, _ := source(a, 8, 8)
	l := Layout{Height: 8, Width: 8, Row: []int{0, 1, 2, 3, 4, 5, 6, 7}, Col: []int{0, 1, 2, 3, 4, 5, 6, 7}, Axes: []Axis{{2, 2}, {2, 2}, {2, 2}}}
	_, d := strip(v, l)
	order, ok := binaryOrder(d, l)
	if !ok || len(order) != 3 || order[2] != 0 {
		t.Fatal(order, ok)
	}
	for i, g := range []Layout{l, permute(l, order)} {
		p, b := strip(v, g)
		p.build(b, g.Axes, true)
		s := p.Stats()
		if s.Coefficients != 32-8*i || s.IndexBytes != 12 {
			t.Fatal(s, p.Steps())
		}
	}
}
