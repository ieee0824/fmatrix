package hierarchy

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func reference(a, x []int64, n, width int, tr bool) []int64 {
	y := make([]int64, len(x))
	for i := range n {
		for j := range n {
			p, q := i, j
			if tr {
				p, q = q, p
			}
			for z := range width {
				y[p*width+z] += a[i*n+j] * x[q*width+z]
			}
		}
	}
	return y
}
func check(t *testing.T, a []int64, p *Matrix, width int, allocs bool) {
	t.Helper()
	x, y := make([]int64, p.n*width), make([]int64, p.n*width)
	work := make([]int64, p.WorkLen())
	for i := range x {
		k := int64(i)
		x[i] = (17*k*k+12*k+5)%123 - 61
		if width > 1 && i%width == 0 {
			x[i] *= 0x6d2b79f5f49cb57a
		}
	}
	for j, f := range []func([]int64, []int64, int, []int64) error{p.Mul, p.MulTranspose} {
		want := reference(a, x, p.n, width, j == 1)
		for i := range y {
			y[i] = -72
		}
		for i := range work {
			work[i] = math.MinInt64
		}
		if err := f(y, x, width, work); err != nil || !slices.Equal(y, want) {
			t.Fatal("product mismatch", j, width, err, p.Stats())
		}
		if allocs {
			if alloc := testing.AllocsPerRun(3, func() {
				if f(y, x, width, work) != nil {
					panic("work")
				}
			}); alloc != 0 || !slices.Equal(y, want) {
				t.Fatal("reuse", j, width, alloc)
			}
		}
		if len(work) > 0 && f(y, x, width, work[1:]) != ErrWork {
			t.Fatal("short scratch")
		}
		if f(y, x[1:], width, work) != ErrShape || f(y, x, -1, work) != ErrShape {
			t.Fatal("shape")
		}
	}
}

// Generate four independently indexed quadrants, then hide both
// global permutations. All transfer corrections are positive.
func sample(b, h int, rng *rand.Rand) []int64 {
	return sampleWithSigns(b, h, rng, false)
}
func sampleWithSigns(b, h int, rng *rand.Rand, signs bool) []int64 {
	flip := func() bool { return signs && rng.IntN(2) == 1 }
	m, n := b/2, b*b
	value := func() int64 { return 2 + rng.Int64N(60000000) }
	type quad func(i, p, j, q int) int64
	side := func() quad {
		D, Z := make([]int64, m*b*b), make([]int64, b*m*m)
		for i := range D {
			D[i] = signedValue(value(), flip())
		}
		for q := range b {
			pi, unit := rng.Perm(m), rng.IntN(m)
			for j := range m {
				w := value()
				neg := flip()
				if j == unit {
					w = 1
				}
				for i := range m {
					x := signedValue(w, neg)
					if (j+m-pi[i])%m < h {
						x = signedValue(w+value(), flip())
					}
					Z[(q*m+i)*m+j] = x
				}
			}
		}
		return func(i, p, j, q int) int64 { return D[(i*b+p)*b+q] * Z[(q*m+i)*m+j] }
	}
	f, r := [2]quad{side(), side()}, [2]quad{side(), side()}
	rows, cols := rng.Perm(n), rng.Perm(n)
	a := make([]int64, n*n)
	for u, x := range rows {
		i, p, g := x/b%m, x%b, x/(m*b)
		for v, y := range cols {
			j, q, k := y/b%m, y%b, y/(m*b)
			if g == k {
				a[u*n+v] = f[g](i, p, j, q)
			} else {
				a[u*n+v] = r[k](j, q, i, p)
			}
		}
	}
	return a
}

func TestHidden(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261230, 125))
	for _, c := range [][2]int{{6, 1}, {8, 1}, {10, 1}, {12, 2}, {14, 3}, {18, 2}} {
		b, h := c[0], c[1]
		m, n := b/2, b*b
		a := sample(b, h, rng)
		original := slices.Clone(a)
		p, err := Compile(a, n)
		if err != nil {
			t.Fatal(err)
		}
		s := p.Stats()
		expected := 2*b*b*b + 4*b*(m-1+m*h)
		if s.Multiplies != expected || s.Additions != expected-n || s.Transfers != 4*b || s.Leaves != 2*b || s.Internal != 1 || s.Levels != 1 || s.Corrections != 4*b*m*h || p.WorkLen() != n/2+b {
			t.Fatal("hidden", b, h, s, expected)
		}
		if !slices.Equal(a, original) {
			t.Fatal("modified input")
		}
		t.Log("n", n, "h", h, "multiply", s.Multiplies, "add", s.Additions, "bytes", p.RetainedBytes(), "scratch", 8*p.WorkLen())
		clear(a)
		check(t, original, p, 1, true)
		check(t, original, p, 4, true)

		// Scale every physical row and column independently. The recovered
		// primitive coefficients need not include a unit anymore.
		for i, x := range original {
			a[i] = x * int64(2+i/n%7) * int64(2+i%n%9)
		}
		scaled, err := Compile(a, n)
		if err != nil || scaled.Stats().Levels != 1 || scaled.Stats().Corrections != 4*b*m*h {
			t.Fatal("scaled", b, err, scaled.Stats())
		}
		check(t, a, scaled, 3, true)
	}
}

func TestRejection(t *testing.T) {
	for _, n := range []int{-5, 0, 1, math.MaxInt} {
		if _, err := Compile(nil, n); err != ErrShape {
			t.Fatal(n, err)
		}
	}
	if new(Matrix).Mul(nil, nil, 1, nil) != ErrShape {
		t.Fatal("zero value")
	}
	rng := rand.New(rand.NewPCG(1768, 3126))
	a := sample(6, 1, rng)
	for j := range 35 {
		n, raw := 36, slices.Clone(a)
		switch j {
		case 0:
			for i := range raw {
				raw[i] = 1
			}
		case 1:
			raw[12] = 0
		case 2:
			raw[13] = math.MinInt64
		default:
			raw[rng.IntN(len(a))]++
		}
		p, err := Compile(raw, n)
		if err != nil || p.Stats().Levels != 0 {
			t.Fatal("damaged coefficient accepted", j, p.Stats(), err)
		}
		check(t, raw, p, 2, true)
	}
	for _, n := range []int{1, 9, 16, 25, 36, 49, 50, 64} {
		a := make([]int64, n*n)
		for i := range a {
			a[i] = math.MaxInt64 - rng.Int64N(1000000)
		}
		p, err := Compile(a, n)
		if err != nil || p.Stats().Levels != 0 || p.RetainedBytes() < 8*uint64(n*n) {
			t.Fatal(n, err)
		}
		original := slices.Clone(a)
		clear(a)
		check(t, original, p, 5, true)
	}
}

// The first two columns have two equal correct ratios and two equal
// incorrect ones. Taking a mode can fail while the median is exact.
func TestTransfer(t *testing.T) {
	m := []int64{
		2, 3, 24, 7, 11, 13,
		2, 3, 5, 7, 11, 20,
		1, 5, 10, 7, 11, 13,
		1, 7, 5, 14, 11, 13,
		1, 3, 5, 11, 14, 13,
		1, 3, 5, 7, 15, 20,
	}
	if h, ok := fit(m, 6); !ok || !slices.Equal(h.v, []int64{1, 3, 5, 7, 11, 13}) || len(h.corrections) != 12 {
		t.Fatal(h)
	}
	if _, ok := fit([]int64{2, 1, 2, 1, 3, 4, 1, 2, 5}, 3); ok {
		t.Fatal("fractional child")
	}
	if _, ok := fit([]int64{2, 6, 24, 34, 2, 6, 28, 36, 8, 16, 10, 14, 12, 14, 10, 14}, 4); ok {
		t.Fatal("ambiguous")
	}
	if times(math.MaxInt64, 2) != 0 || lcm(math.MaxInt64-1, math.MaxInt64) != 0 || compare(ratio{math.MaxInt64, math.MaxInt64 - 1}, ratio{math.MaxInt64 - 1, math.MaxInt64 - 2}) >= 0 {
		t.Fatal("wide arithmetic")
	}
	rng := rand.New(rand.NewPCG(125, 2))
	for size := 3; size <= 18; size++ {
		for h := 1; 2*h < size; h++ {
			for rep := range 12 {
				scale := int64([]int{1, 2, 6, 24}[rep%4])
				v, perm := make([]int64, size), rng.Perm(size)
				for j := range v {
					v[j] = scale * (1 + rng.Int64N(20))
				}
				data := make([]int64, size*size)
				for i := range size {
					d := 1 + rng.Int64N(10000)
					for j, w := range v {
						if (j+size-perm[i])%size < h {
							w += (1 + rng.Int64N(6)) * int64(rep%3+1)
						}
						data[i*size+j] = w * d
					}
				}
				orig := slices.Clone(data)
				tr, ok := fit(data, size)
				if !ok || len(tr.corrections) != size*h {
					t.Fatal(size, h, tr)
				}
				for i := range size {
					d := orig[i*size] / data[i*size]
					for j := range size {
						idx := i*size + j
						if data[idx]*d != orig[idx] || (data[idx] > tr.v[j]) != ((j+size-perm[i])%size < h) {
							t.Fatal("mismatch", size, h, i, j)
						}
					}
				}
			}
		}
	}
}
