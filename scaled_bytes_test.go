package fmatrix

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func checkPair(t *testing.T, a, b []float32, m, k, n int) {
	t.Helper()
	s, ok := PackScaledBytes(a, b, m, k, n)
	if !ok {
		t.Fatalf("rejected %dx%dx%d", m, k, n)
	}
	aa, bb := make([]float32, len(a)), make([]float32, len(b))
	s.Unpack(aa, bb)
	same := func(x, y float32) bool { return math.Float32bits(x) == math.Float32bits(y) }
	if !slices.EqualFunc(a, aa, same) || !slices.EqualFunc(b, bb, same) {
		t.Fatal("input bits changed")
	}
	stream := s.AppendTo([]byte{3, 4, 5})
	if len(stream) != 3+s.Bytes() || s.Bytes()%4 != 0 || stream[2] != 5 || s.LeftBytes() > s.Bytes() {
		t.Fatal("payload accounting")
	}
	c := make([]float32, m*n)
	s.Mul(c)
	for i := range m {
		for j := range n {
			sum := 0.
			for l := range k {
				sum += float64(a[i*k+l]) * float64(b[l*n+j])
			}
			if c[i*n+j] != float32(sum) {
				t.Fatalf("[%d,%d] got %g want %g", i, j, c[i*n+j], sum)
			}
		}
	}
	if alloc := testing.AllocsPerRun(2, func() { s.Mul(c) }); alloc != 0 {
		t.Fatalf("allocated %g", alloc)
	}
}

func TestScaledBytePairs(t *testing.T) {
	checkPair(t, []float32{127, 254}, []float32{127, 63.5}, 1, 2, 1)
	checkPair(t, []float32{0, 0, 0, 0, 0, 0}, []float32{1, 0, 2, 0, 0, 0}, 2, 3, 2)
	checkPair(t, []float32{-128, 127, 0}, []float32{-128, 127, 1}, 1, 3, 1)
	checkPair(t, []float32{math.Float32frombits(1 << 23)}, []float32{1}, 1, 1, 1)
	checkPair(t, []float32{float32(math.Ldexp(127, 100))}, []float32{127}, 1, 1, 1)
	for _, x := range []float32{math.Float32frombits(1 << 31), math.SmallestNonzeroFloat32, float32(math.Inf(-1)), float32(math.NaN()), math.MaxFloat32, 257, 0.1} {
		if _, ok := PackScaledBytes([]float32{x}, []float32{1}, 1, 1, 1); ok {
			t.Fatal("accepted", x)
		}
	}
	if _, ok := PackScaledBytes([]float32{127, 254}, []float32{127, 127}, 1, 2, 1); ok {
		t.Fatal("conflicting middle scales")
	}
	if _, ok := PackScaledBytes([]float32{127, 127, 127, 254}, []float32{0, 0}, 2, 2, 1); ok {
		t.Fatal("inconsistent cycle")
	}
	if _, ok := PackScaledBytes([]float32{math.Float32frombits(1 << 23)}, []float32{.5}, 1, 1, 1); ok {
		t.Fatal("would flush a subnormal result")
	}
	if _, ok := PackScaledBytes(nil, nil, 0, 1, 1); ok {
		t.Fatal("invalid shape")
	}
	rng := rand.New(rand.NewPCG(403, 372))
	for _, shape := range [][3]int{{3, 5, 7}, {31, 63, 19}, {17, 70, 260}, {65, 128, 127}, {1, 8192, 1}} {
		m, k, n := shape[0], shape[1], shape[2]
		e := make([]int, m+k+n)
		for i := range e {
			e[i] = rng.IntN(65) - 32
		}
		a, b := make([]float32, m*k), make([]float32, k*n)
		for z := range a {
			a[z] = float32(math.Ldexp(float64(rng.IntN(256)-128), e[z/k]-e[m+z%k]))
		}
		for z := range b {
			b[z] = float32(math.Ldexp(float64(rng.IntN(256)-128), e[m+z/n]-e[m+k+z%n]))
		}
		checkPair(t, a, b, m, k, n)
	}
	// Maximum dot product and conversion beyond float32 integer precision.
	a, b := make([]float32, 8192), make([]float32, 8192)
	for i := range a {
		a[i], b[i] = -128, -128
	}
	checkPair(t, a, b, 1, 8192, 1)
	a[0], b[0] = 1, 3
	checkPair(t, a, b, 1, 8192, 1)
}

// Independent oracle. Enumerate byte scales by exact binary shifts in
// float64 and detect negative cycles by Floyd-Warshall on the tiny graph.
func byteOracle(a, b []float32, m, k, n int) bool {
	nodes := m + k + n
	g := make([][]int, nodes)
	for i := range g {
		g[i] = make([]int, nodes)
		for j := range g[i] {
			if i != j {
				g[i][j] = 1000000
			}
		}
	}
	add := func(i, j, lo, hi int) { g[i][j] = min(g[i][j], -lo); g[j][i] = min(g[j][i], hi) }
	elem := func(i, j int, v float32) {
		if v == 0 {
			return
		}
		lo, hi := 1000, -1000
		for h := -150; h <= 127; h++ {
			x := math.Ldexp(float64(v), -h)
			if x >= -128 && x <= 127 && x == math.Trunc(x) {
				lo = min(lo, h)
				hi = max(hi, h)
			}
		}
		add(i, j, lo, hi)
	}
	for z, x := range a {
		elem(z/k, m+z%k, x)
	}
	for z, x := range b {
		elem(m+z/n, m+k+z%n, x)
	}
	for i := range m {
		for j := range n {
			add(i, m+k+j, -126, 100)
		}
	}
	for p := range nodes {
		for i := range nodes {
			for j := range nodes {
				g[i][j] = min(g[i][j], g[i][p]+g[p][j])
			}
			if g[i][i] < 0 {
				return false
			}
		}
	}
	return true
}
func TestByteOracle(t *testing.T) {
	rng := rand.New(rand.NewPCG(6111, 7))
	for trial := 0; trial < 1200; trial++ {
		m, k, n := 1+rng.IntN(4), 1+rng.IntN(4), 1+rng.IntN(4)
		a, b := make([]float32, m*k), make([]float32, k*n)
		for _, x := range [][]float32{a, b} {
			for i := range x {
				if rng.IntN(3) == 0 {
					continue
				}
				q := rng.IntN(13) - 6
				if trial%3 == 0 {
					q = rng.IntN(240) - 120
				}
				x[i] = float32(math.Ldexp(float64(rng.IntN(255)-127), q))
			}
		}
		_, ok := PackScaledBytes(a, b, m, k, n)
		if ok != byteOracle(a, b, m, k, n) {
			t.Fatalf("inconsistent decision %v %v %v", ok, a, b)
		}
	}
}
