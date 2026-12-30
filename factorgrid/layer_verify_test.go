package factorgrid

import (
	"math"
	"math/rand/v2"
	"testing"
)

// Enumerate all integer endpoint assignments independently.
// A square cross ratio alone is not an integer certificate.
func TestAllJohnsonTwo(t *testing.T) {
	valid := map[[4]int64]int64{}
	const top = 8
	for q := int64(2); q <= top; q++ {
		for i := int64(1); i <= top; i++ {
			for j := int64(1); j <= top; j++ {
				for k := int64(1); k <= top; k++ {
					for h := int64(1); h <= top; h++ {
						a, b, c, d := i*k, i*h*q, j*k*q, j*h
						if max(a, b, c, d) <= top {
							valid[[4]int64{a, b, c, d}] = q
							valid[[4]int64{b, a, d, c}] = q
						}
					}
				}
			}
		}
	}
	for mask := range top * top * top * top {
		var a [4]int64
		x := mask
		for i := range a {
			a[i], x = int64(1+x%top), x/top
		}
		v, _ := source(a[:], 2, 2)
		p, err := identifyLayer(v)
		if want, ok := valid[a]; (err == nil) != ok || ok && p.base != uint64(want) {
			t.Fatal(a, want, p, err)
		}
	}
	t.Log("accepted", len(valid))
	v, _ := source([]int64{-1, math.MinInt64, math.MinInt64, -1}, 2, 2)
	p, err := identifyLayer(v)
	if err != nil || p.base != uint64(1)<<63 {
		t.Fatal(err, p)
	}
}

func TestRecognizeLayer(t *testing.T) {
	rng := rand.New(rand.NewPCG(230, 9))
	for k := 2; k <= 11; k++ {
		for r := 1; r <= k/2; r++ {
			for rep, q := range []int64{2, 3, 4, 257} {
				a, x, y := plantedLayer(rng, k, r, q, rep+2, rep)
				v, _ := source(a, len(x), len(y))
				p, err := identifyLayer(v)
				if err != nil || p.base != uint64(q) || p.k != k || p.r != r {
					t.Fatal(k, r, q, p, err)
				}
				i := rng.IntN(len(a))
				if a[i] < 0 {
					a[i]--
				} else {
					a[i]++
				}
				if p, err := identifyLayer(v); err != ErrJohnson {
					t.Fatal("one cell changed", k, r, i, p)
				}
			}
		}
	}
	v, _ := source([]int64{1, 1, 1, 1, 2, 2, 1, 3, 3}, 3, 3)
	if _, ok := v.pairMetric(); !ok {
		t.Fatal("unexpected early rejection")
	}
	if _, err := identifyLayer(v); err != ErrJohnson {
		t.Fatal("unchecked copies")
	}
}

// Labels for this layer cannot be represented as single uint64 masks.
func TestBeyondWord(t *testing.T) {
	const k = 65
	var pair [][2]int
	for i := range k {
		for j := range i {
			pair = append(pair, [2]int{i, j})
		}
	}
	n := len(pair)
	a := make([]int64, n*n)
	for i, x := range pair {
		for j, y := range pair {
			q := int64(9)
			if x == y {
				q = 1
			} else if x[0] == y[0] || x[0] == y[1] || x[1] == y[0] || x[1] == y[1] {
				q = 3
			}
			a[(n-i-1)*n+j] = q
		}
	}
	v, _ := source(a, n, n)
	p, err := identifyLayer(v)
	if err != nil || p.k != k || p.r != 2 || p.base != 3 {
		t.Fatal(err)
	}
}

func TestInvalidLayers(t *testing.T) {
	rng := rand.New(rand.NewPCG(230, 37))
	for range 5000 {
		m, n := 1+rng.IntN(12), 1+rng.IntN(11)
		a := make([]int64, m*n)
		for i := range a {
			a[i] = int64(1 + rng.IntN(3))
		}
		v, _ := source(a, m, n)
		if z, err := identifyLayer(v); err == nil && z.base != 2 && z.base != 3 {
			t.Fatal(a, z)
		}
	}
}
