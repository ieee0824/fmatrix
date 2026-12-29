package factorgrid

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestRadialAssignments(t *testing.T) {
	rng := rand.New(rand.NewPCG(244, 57))
	cases, cells := 0, 0
	run := func(k int, w []uint64) {
		a, x, y := radialFixture(rng, k, w, cases%4, cases%7)
		v, err := source(a, len(x), len(y))
		if err != nil {
			t.Fatal(err)
		}
		l, p, err := identifyRadial(v)
		if err != nil || l.k != k || l.r != len(w)-1 {
			t.Fatal(k, w, p, err)
		}
		masks := layerMasks(k, l.r)
		for i, u := range l.rows {
			for j, b := range l.cols {
				d := bits.OnesCount(uint(masks[u.index()] &^ masks[b.index()]))
				if u.scale*b.scale*int64(p[d]) != a[i*len(y)+j] {
					t.Fatal(k, w, p, i, j)
				}
				cells++
			}
		}
		cases++
	}
	// All orders, including a strictly reversed profile, up to weight 4.
	for r := 1; r <= 4; r++ {
		w := []uint64{6, 5, 11, 2, 13}[:r+1]
		var visit func(int)
		visit = func(i int) {
			if i == len(w) {
				run(2*r, w)
				run(2*r+1, w)
				return
			}
			for j := i; j < len(w); j++ {
				w[i], w[j] = w[j], w[i]
				visit(i + 1)
				w[i], w[j] = w[j], w[i]
			}
		}
		visit(0)
	}
	for i := range 6 {
		w := make([]uint64, 6)
		for j, b := range rng.Perm(6) {
			w[j] = uint64(b + 1)
		}
		run(10+i%2, w)
	}
	run(16, []uint64{91, 33, 10})
	t.Log("recovered profiles", cases, "checked physical cells", cells)
	v, _ := source([]int64{math.MinInt64, -1, -1, math.MinInt64}, 2, 2)
	if l, _, err := identifyRadial(v); err != nil || l.r != 1 {
		t.Fatal(err)
	}
}

func TestRadialFailures(t *testing.T) {
	rng := rand.New(rand.NewPCG(244, 66))
	a, x, y := radialFixture(rng, 8, []uint64{13, 5, 31, 3, 2}, 0, 0)
	m, n := len(x), len(y)
	for _, shape := range [][2]int{{m - 1, n}, {m, n}} {
		if shape[0] == m {
			a[len(a)-1]++
		}
		v, err := source(a[:shape[0]*n], shape[0], n)
		if err != nil {
			t.Fatal(err)
		}
		if _, _, err := identifyRadial(v); err != ErrJohnson {
			t.Fatal("accepted", shape)
		}
	}
	for k := 2; k <= 10; k++ {
		a := make([]int64, k*k)
		for i := range a {
			a[i] = int64(i/k + 1)
		}
		v, _ := source(a, k, k)
		if _, _, err := identifyRadial(v); err != ErrJohnson {
			t.Fatal(k)
		}
	}
}

// Even exhaustive verification cannot disambiguate all distance
// assignments. On J(6,3) a permutation swaps distances 1 and 2.
func TestAmbiguousDistance(t *testing.T) {
	masks := layerMasks(6, 3)
	alt := func(x int) int {
		if x == 7 || x == 56 {
			return x
		}
		inv := bits.OnesCount(uint(x&7)) == 1
		if inv {
			x ^= 63
		}
		i := bits.TrailingZeros(uint(7 &^ x))
		j := bits.TrailingZeros(uint(x >> 3))
		y := 7 ^ (1 << ((i + j) % 3)) ^ (8 << ((i - j + 3) % 3))
		if !inv {
			y ^= 63
		}
		return y
	}
	w := [4]int64{1, 2, 4, 8}
	g := [4]int64{1, 4, 2, 8}
	a := make([]int64, len(masks)*len(masks))
	seen := map[int]bool{}
	for i, x := range masks {
		if seen[alt(x)] {
			t.Fatal("not a permutation")
		}
		seen[alt(x)] = true
		for j, y := range masks {
			d := bits.OnesCount(uint(x &^ y))
			e := bits.OnesCount(uint(alt(x) &^ alt(y)))
			if w[d] != g[e] {
				t.Fatal(x, y, d, e)
			}
			a[i*len(masks)+j] = w[d]
		}
	}
	v, _ := source(a, 20, 20)
	z, _ := v.level()
	for _, p := range [][]uint64{{1, 2, 4, 8}, {8, 4, 2, 1}, {1, 4, 2, 8}, {8, 2, 4, 1}} {
		if _, ok := z.tryProfile(p); !ok {
			t.Fatal(p)
		}
	}
}

func TestIntegralScaleBoundary(t *testing.T) {
	for _, a := range [][]int64{{1, 4, 1, 1}, {1, 3, 3, 4}} {
		v, _ := source(a, 2, 2)
		if _, _, err := identifyRadial(v); err != ErrJohnson {
			t.Fatal(a)
		}
		for i := range a {
			a[i] *= 2
		}
		if _, _, err := identifyRadial(v); err != nil {
			t.Fatal(a, err)
		}
	}
}
