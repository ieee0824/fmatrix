package residual

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func mustStates(t *testing.T, p *Plan) *StateProduct {
	t.Helper()
	q, err := p.Separate()
	if err != nil {
		t.Fatal(err)
	}
	if q.Products() > p.stats.Products || 4*q.Products() < p.stats.Products && q.FallbackColumns() == 0 {
		t.Fatalf("path has %d products, states %d", p.stats.Products, q.Products())
	}
	return q
}

// All binary pairs with two inner coordinates and four observations
// on each side. The DP independently considers two additional states.
func TestStateBinaryPairs(t *testing.T) {
	type fixture struct {
		a, b [8]float32
		cost [2]int64
	}
	var x [256]fixture
	for h := range x {
		for j := 0; j < 8; j++ {
			v := float32((h >> j) & 1)
			x[h].b[j] = v
			x[h].a[(j%4)*2+j/4] = v
		}
		x[h].cost = [2]int64{int64(costDP(x[h].b[:4])), int64(costDP(x[h].b[4:]))}
	}
	sharp := 0
	for i := range x {
		for j := range x {
			l, r := &x[i], &x[j]
			p := must(t, l.a[:], r.b[:], 4, 2, 4, Options{})
			q := mustStates(t, p)
			products := l.cost[0]*r.cost[0] + l.cost[1]*r.cost[1]
			if q.Products() != products || q.FallbackColumns() != 0 {
				t.Fatal(i, j, products, q.Products())
			}
			if products > 0 && products*4 == p.stats.Products {
				sharp++
			}
			var data [16]float32
			q.Mul(data[:], make([]float32, q.WorkFloats()), make([]uint64, q.ScratchWords()))
			for h, v := range data {
				if v != l.a[h/4*2]*r.b[h%4]+l.a[h/4*2+1]*r.b[4+h%4] {
					t.Fatal(i, j, h, v)
				}
			}
		}
	}
	if sharp == 0 {
		t.Fatal("expected sharp fourfold bound")
	}
	t.Log("sharp nonzero pairs", sharp)
}

func TestStateProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(199, 381))
	for trial := range 180 {
		m, k, n := 1+rng.IntN(44), 1+rng.IntN(38), 1+rng.IntN(145)
		switch trial {
		case 0:
			m, k, n = 1, 1, 1
		case 1:
			m, k, n = 31, 5, 63
		case 2:
			m, k, n = 21, 29, 64
		case 3:
			m, k, n = 1, 9, 65
		case 4:
			m, k, n = 130, 2, 1
		}
		a, b := make([]float32, m*k), make([]float32, k*n)
		for h := range a {
			if h >= k && rng.IntN(4) != 0 {
				a[h] = a[h-k]
			} else {
				a[h] = float32(rng.IntN(7)-3) / 4
			}
		}
		for h := range b {
			if h%n != 0 && rng.IntN(5) != 0 {
				b[h] = b[h-1]
			} else {
				b[h] = float32(rng.IntN(7)-3) / 8
			}
		}
		if trial%11 == 0 {
			clear(a)
		}
		if trial%12 == 0 {
			clear(b)
		}
		p := must(t, a, b, m, k, n, Options{})
		q := mustStates(t, p)
		u, v := make([]float32, m*k), make([]float32, k*n)
		q.Unpack(u, v)
		if !slices.Equal(a, u) || !slices.Equal(b, v) || q.FallbackColumns() != 0 || !q.ProductGrid().Exact() {
			t.Fatal(trial, q.ProductGrid())
		}
		lc, lp, rc, rp := q.Counts()
		if got := int64(8 * (m + k + 1 + lc + lp + rc + rp)); got != q.Bytes() {
			t.Fatal(got, q.Bytes())
		}
		c := make([]float32, m*n+1)
		y := make([]float32, q.WorkFloats()+1)
		bits := make([]uint64, q.ScratchWords()+1)
		for h := range c {
			c[h] = float32(math.NaN())
		}
		for h := range y {
			y[h] = float32(math.NaN())
		}
		for h := range bits {
			bits[h] = ^uint64(0)
		}
		q.Mul(c[:m*n], y, bits)
		for h, z := range c[:m*n] {
			var want float32
			for j := range k {
				want += a[(h/n)*k+j] * b[j*n+h%n]
			}
			if z != want {
				t.Fatalf("trial %d at %d got %g want %g", trial, h, z, want)
			}
		}
		row, state := make([]float32, n), make([]float32, n)
		seen := 0
		visit := func(i int, d []float32) bool {
			if i != seen || len(d) != n || cap(d) != n || !slices.Equal(c[i*n:(i+1)*n], d) {
				t.Fatal("visit", trial, i)
			}
			seen++
			return true
		}
		if !q.Visit(row, state, bits, visit) || seen != m {
			t.Fatal("visit length")
		}
		if trial < 5 {
			if testing.AllocsPerRun(4, func() {
				q.Mul(c[:m*n], y, bits)
				seen = 0
				q.Visit(row, state, bits, visit)
			}) != 0 {
				t.Fatal("unexpected allocation")
			}
		}
		if !math.IsNaN(float64(c[m*n])) || !math.IsNaN(float64(y[len(y)-1])) || bits[len(bits)-1] != ^uint64(0) {
			t.Fatal("guard")
		}
	}
}

func TestStateImplicitAndFallback(t *testing.T) {
	// 4 GiB per dense array. Only two small changes in each operand.
	const d = 32768
	e := []Change{{0, 7, 1}, {1, 7, -1}}
	p, err := FromChanges(d, d, d, e, e)
	if err != nil {
		t.Fatal(err)
	}
	q := mustStates(t, p)
	if q.Products() != 1 || q.WorkFloats() != 0 || q.ScratchWords() != 0 {
		t.Fatal(q.Counts())
	}
	count := 0
	if q.Visit(make([]float32, d), make([]float32, d), nil, func(i int, row []float32) bool {
		count++
		if row[0] != float32(1-i) || row[1] != 0 || row[d-1] != 0 {
			t.Fatal("wrong implicit product")
		}
		return i == 0
	}) || count != 2 {
		t.Fatal("early stop")
	}
	a := []float32{1, 1, 0, 0x1p-30, 0x1p-30}
	p = must(t, a, a, 5, 1, 5, Options{})
	q = mustStates(t, p)
	if q.FallbackColumns() != 2 || q.ProductGrid().Exact() {
		t.Fatal(q.FallbackColumns(), q.ProductGrid())
	}
	x, y := make([]float32, 5), make([]float32, 5)
	q.Unpack(x, y)
	if !slices.Equal(x, a) || !slices.Equal(y, a) {
		t.Fatal(x, y)
	}
	p.right.value[1] = 0x1p-30
	if _, err := p.Separate(); err != ErrChanges {
		t.Fatal(err)
	}
	p.right.parent[2] = 0
	if _, err := p.Separate(); err != ErrOptions {
		t.Fatal(err)
	}
}
