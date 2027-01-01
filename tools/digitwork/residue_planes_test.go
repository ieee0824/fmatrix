package digitwork

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func residueInputs(m, k, n int) ([]int8, []int8) {
	rng := rand.New(rand.NewPCG(uint64(k), uint64(m+n)))
	a, b := make([]int8, m*k), make([]int8, k*n)
	for i := range a {
		a[i] = int8(rng.IntN(3) - 1)
	}
	for i := range b {
		b[i] = int8(rng.IntN(3) - 1)
	}
	return a, b
}

// Use an actual binary32 accumulation, including for the rounding
// counterexample. The integer reference never passes through the packing.
func residueMeasured(l *ResidueLeft, b []int8, n int) []float32 {
	a, z := make([]float32, l.h*l.k), make([]float32, l.h*n)
	l.Pack(a)
	for i := range l.h {
		for q := range l.k {
			for j := range n {
				z[i*n+j] += a[i*l.k+q] * float32(b[q*n+j])
			}
		}
	}
	return z
}

func TestResiduePlanes(t *testing.T) {
	for _, shape := range [][3]int{
		{1, 1, 1}, {2, 7, 63}, {3, 8, 64}, {4, 9, 65}, {5, 17, 127}, {6, 63, 128},
		{7, 64, 129}, {8, 65, 9}, {11, 640, 66}, {12, 768, 7}, {10, 1024, 71}, {5, 1152, 65},
	} {
		m, k, n := shape[0], shape[1], shape[2]
		a, b := residueInputs(m, k, n)
		want := make([]float32, m*n)
		for i := range m {
			for j := range n {
				x := 0
				for q := range k {
					x += int(a[i*k+q]) * int(b[q*n+j])
				}
				want[i*n+j] = float32(x)
			}
		}
		r := NewResidueRight(b, k, n)
		cache := r.Tables(4)
		for _, mods := range [][2]int{{2, 2}, {2, 4}, {4, 2}, {4, 4}} {
			l := NewResidueLeft(a, m, k, mods[0], mods[1])
			p := NewResiduePlanes(l, r)
			z := residueMeasured(l, b, n)
			tables := []*ResidueTables{nil, cache, nil}
			if mods == [2]int{2, 2} {
				tables = append(tables, r.Tables(2))
			}
			for trial, tab := range tables {
				if trial == 1 {
					l.PrepareSupport()
					r.PrepareSupport()
				}
				p.Mul(tab)
				for i := 0; i < min(m, 2*l.h); i++ {
					for j := range n {
						w := int(want[i*n+j]) & (mods[i/l.h] - 1)
						if got := p.At(i, j); got != w {
							t.Fatalf("shape=%v mods=%v (%d,%d) got=%d want=%d", shape, mods, i, j, got, w)
						}
					}
				}
				for _, layer := range p.layer {
					for _, plane := range [][]uint64{layer.lo, layer.hi} {
						if n%64 == 0 || len(plane) == 0 {
							continue
						}
						for _, x := range plane[len(plane)-layer.rows:] {
							if x>>(n%64) != 0 {
								t.Fatal("nonzero column padding")
							}
						}
					}
				}
				dst := make([]float32, m*n)
				stats := p.Recover(dst, z)
				if !slices.Equal(dst, want) || stats.DirectDots > m*n || stats.Support > m*n {
					t.Fatalf("shape=%v mods=%v trial=%d repairs=%+v", shape, mods, trial, stats)
				}
			}
		}
	}
}

func TestResidueUniqueDigit(t *testing.T) {
	for _, b := range []int{3, 5, 7, 15, 127, 201} {
		for _, m := range []int{2, 4} {
			for w := 0; w <= 3*b; w++ {
				for x := -w; x <= w; x++ {
					// The two nearest other representatives are x +/- mb.
					unique := x-m*b < -w && x+m*b > w
					z := x + b*((w+x)%17-8)
					got, ok := residueDigit(z, b, m, x&(m-1), w)
					if ok != unique || ok && x != got {
						t.Fatalf("b=%d mod=%d w=%d x=%d got=(%d,%v)", b, m, w, x, got, ok)
					}
				}
			}
		}
	}
}

// Force small bases to exercise simultaneous carries, ties and propagation.
func residueForceBases(l *ResidueLeft, b, c int) {
	p := &l.plan[0]
	p.b, p.c = b, c
	w := p.weight
	p.limit = 1<<25 - int64(w[0]) - int64(b)*(int64(w[1])+int64(c)*int64(w[2]))
}

func TestResidueRepairOrder(t *testing.T) {
	const k = 32
	for _, tc := range []struct {
		want     [3]int
		low, mid int
	}{
		{[3]int{8, 4, 1}, 0, 0},
		{[3]int{-8, -4, -1}, 0, 0},
		{[3]int{10, 3, -1}, 1, 0},
		{[3]int{-10, -14, 1}, 1, 1},
		{[3]int{2, 14, -1}, 0, 1},
	} {
		a, b := make([]int8, 3*k), make([]int8, k)
		for q := range b {
			b[q] = 1
		}
		for i, x := range tc.want {
			for q := 0; q < max(x, -x); q++ {
				if x < 0 {
					a[i*k+q] = -1
				} else {
					a[i*k+q] = 1
				}
			}
		}
		l := NewResidueLeft(a, 3, k, 4, 4)
		residueForceBases(l, 5, 7)
		r := NewResidueRight(b, k, 1)
		z := residueMeasured(l, b, 1)
		clear(a)
		clear(b)
		p := NewResiduePlanes(l, r)
		p.Mul(nil)
		dst := make([]float32, 3)
		stats := p.Recover(dst, z)
		if stats.Low != tc.low || stats.Middle != tc.mid || stats.DirectDots != tc.low+tc.mid {
			t.Fatal(tc, stats)
		}
		for i, w := range tc.want {
			if dst[i] != float32(w) {
				t.Fatal(tc, dst)
			}
		}
	}
}

func TestResidueSupportAndRounding(t *testing.T) {
	const k = 1024
	a, b := make([]int8, 3*k), make([]int8, k)
	for i := range a {
		a[i] = 1
	}
	b[k-1] = 1
	l := NewResidueLeft(a, 3, k, 2, 2)
	r := NewResidueRight(b, k, 1)
	p := NewResiduePlanes(l, r)
	p.Mul(nil)
	z, dst := residueMeasured(l, b, 1), make([]float32, 3)
	if stats := p.Recover(dst, z); stats.Main != 1 || stats.DirectDots != 3 {
		t.Fatal(stats)
	}
	l.PrepareSupport()
	r.PrepareSupport()
	if stats := p.Recover(dst, z); stats.Support != 3 || stats.DirectDots != 0 || !slices.Equal(dst, []float32{1, 1, 1}) {
		t.Fatal("shared support", dst, stats)
	}
	// Only the digit bounds need help when the packed magnitude is small.
	residueForceBases(l, 5, 7)
	if stats := p.Recover(dst, residueMeasured(l, b, 1)); stats.Support != 2 || stats.DirectDots != 0 ||
		!slices.Equal(dst, []float32{1, 1, 1}) {
		t.Fatal("digit support", dst, stats)
	}

	// 441*195^2 + 42*195 + 1 = 2^24. The next +1 is lost.
	clear(a)
	for i := range b {
		b[i] = 1
	}
	for i := range 441 {
		a[2*k+i] = 1
		a[2*k+485+i] = -1
	}
	for i := range 42 {
		a[k+441+i] = 1
		a[k+926+i] = -1
	}
	a[483], a[484], a[925] = 1, 1, 1
	l = NewResidueLeft(a, 3, k, 4, 4)
	residueForceBases(l, 195, 195)
	r = NewResidueRight(b, k, 1)
	l.PrepareSupport()
	r.PrepareSupport()
	p = NewResiduePlanes(l, r)
	p.Mul(r.Tables(4))
	z = residueMeasured(l, b, 1)
	if z[0] != 2 {
		t.Fatal("rounded measurement", z)
	}
	if stats := p.Recover(dst, z); stats.Main != 1 || stats.DirectDots != 3 || !slices.Equal(dst, []float32{3, 0, 0}) {
		t.Fatal("rounded output was accepted", stats, dst)
	}
}

func TestResidueMisuse(t *testing.T) {
	l := NewResidueLeft([]int8{1, 0, -1}, 3, 1, 2, 4)
	r := NewResidueRight([]int8{1}, 1, 1)
	p := NewResiduePlanes(l, r)
	for i, f := range []func(){
		func() { NewResidueLeft([]int8{1}, 1, 1, 3, 4) },
		func() { NewResidueLeft([]int8{2}, 1, 1, 2, 4) },
		func() { NewResidueRight([]int8{-2}, 1, 1) },
		func() { NewResiduePlanes(l, NewResidueRight([]int8{0, 0}, 2, 1)) },
		func() { p.At(0, 0) },
		func() { p.Recover(make([]float32, 3), make([]float32, 1)) },
		func() { p.Mul(r.Tables(2)) },
		func() { p.Mul(NewResidueRight([]int8{1}, 1, 1).Tables(4)) },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Fatalf("case %d accepted", i)
				}
			}()
			f()
		}()
	}
}

var residueCases = []struct {
	k, low, mid, limit int
	maxGroups, maxDots float64
}{
	{640, 2, 2, 1525, 20.243, 0.000222},
	{768, 2, 4, 1918, 0.000646, 0.00000154},
	{1024, 4, 4, 2416, 0.29983, 7.31e-11},
	{1152, 4, 4, 2416, 296232, 5.05e-13},
}

// P(S_k > limit) for independent terms with the specified polynomial
// numerator and denominator 81. Fold the tail directly, avoiding 1-CDF.
func residueTail(k, limit int, coeff []int) float64 {
	deg := len(coeff) - 1
	p, q := make([]float64, k*deg+1), make([]float64, k*deg+1)
	p[0] = 1
	for n := 1; n <= k; n++ {
		for j := 0; j <= n*deg; j++ {
			v := 0.0
			for i := 0; i <= min(j, deg); i++ {
				v += float64(coeff[i]) * p[j-i]
			}
			q[j] = v / 81
		}
		p, q = q, p
	}
	sum := 0.0
	for _, v := range p[limit+1:] {
		sum += v
	}
	return sum
}

func TestResiduePlaneCosts(t *testing.T) {
	const h, n = 512, 1536
	for _, tc := range residueCases {
		k, u, v, l := tc.k, tc.low, tc.mid, tc.limit
		// Exact integer comparison for the sufficient AM-GM bound.
		fits := func(x int) bool {
			y := int64(3*(x+2*u+3*v) + u)
			return y*y*y <= 729*(1<<25)*int64(u*v)
		}
		if !fits(l) || fits(l+1) || 2*k+4*max(u, v) > l {
			t.Fatal("margin", tc)
		}
		groups := 6 * h * n * residueTail(k, l+2*k, []int{2, 8, 11, 14, 20, 8, 2, 8, 8})
		one := math.Pow(1.0/3+4*math.Sqrt2/9, float64(k))
		dots := 3 * h * n * (6*one + 2*residueTail(k, l, []int{7, 28, 30, 8, 8}))
		if groups > tc.maxGroups || dots > tc.maxDots {
			t.Fatal(tc, groups, dots)
		}
		four := 0
		if u == 4 {
			four += h
		}
		if v == 4 {
			four += h
		}
		two := 2*h - four
		tiles := (n + 63) / 64
		blocks := (k + 7) / 8
		setup := 0
		for start := 0; start < k; start += 8 {
			g := min(k-start, 8)
			setup += tiles * ((1 << g) - 1 - g)
		}
		if four > 0 {
			setup *= 4
		}
		t.Logf("K=%d mod=(%d,%d) main=%d setup=%d reads=%d updates=%d groups<=%.10g dots with support<=%.10g",
			k, u, v, h*k*n, setup, tiles*blocks*(two+3*four), tiles*blocks*(two+5*four), groups, dots)
	}
}

// The main floating-point product and the final scalar recovery are
// deliberately outside these benchmarks. Each subbenchmark performs
// exactly the named preparation or modular product.
func BenchmarkResiduePlanes(b *testing.B) {
	const m, n = 1536, 1536
	for _, tc := range residueCases {
		b.Run(fmt.Sprintf("K%d", tc.k), func(b *testing.B) {
			a, x := residueInputs(m, tc.k, n)
			l := NewResidueLeft(a, m, tc.k, tc.low, tc.mid)
			r := NewResidueRight(x, tc.k, n)
			p := NewResiduePlanes(l, r)
			mod := max(tc.low, tc.mid)
			b.Run("Left", func(b *testing.B) {
				for b.Loop() {
					NewResidueLeft(a, m, tc.k, tc.low, tc.mid)
				}
			})
			b.Run("Right", func(b *testing.B) {
				for b.Loop() {
					NewResidueRight(x, tc.k, n)
				}
			})
			b.Run("Tables", func(b *testing.B) {
				for b.Loop() {
					r.Tables(mod)
				}
			})
			b.Run("Stream", func(b *testing.B) {
				for b.Loop() {
					p.Mul(nil)
				}
			})
			b.Run("Cached", func(b *testing.B) {
				tab := r.Tables(mod)
				for b.Loop() {
					p.Mul(tab)
				}
			})
		})
	}
}
