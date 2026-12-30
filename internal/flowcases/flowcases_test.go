package flowcases

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

var methods = []string{"csc", "cscdiff", "ddc4zero"}

// Use an independent unsigned triple loop, including wraparound.
func direct(a, x []int64, m, k, n int) []int64 {
	y := make([]int64, m*n)
	for i := range m {
		for h := range n {
			var sum uint64
			for j := range k {
				sum += uint64(a[i*k+j]) * uint64(x[j*n+h])
			}
			y[i*n+h] = int64(sum)
		}
	}
	return y
}

func verify(t *testing.T, c Case) {
	t.Helper()
	var want [4][]int64
	for i, x := range c.B {
		want[i] = direct(c.A, x, c.M, c.K, c.N)
	}
	for _, name := range methods {
		p, err := Compile(name, c.A, c.M, c.K)
		if err != nil || p.RetainedBytes() == 0 {
			t.Fatalf("%s/%s: compile %v", c.Name, name, err)
		}
		w := make([]int64, p.WorkLen(c.N)+1)
		dst := make([]int64, c.M*c.N)
		for i, x := range c.B {
			for j := range dst {
				dst[j] = ^want[i][j]
			}
			for j := range w {
				w[j] = -703
			}
			if err := p.Mul(dst, x, c.N, w); err != nil || !slices.Equal(dst, want[i]) || w[len(w)-1] != -703 {
				t.Fatalf("%s/%s %dx%dx%d right %d: result or scratch, err=%v", c.Name, name, c.M, c.K, c.N, i, err)
			}
		}
	}
}

// A small word checksum fixes the independently generated fixture values.
// It uses ordinary uint32 wraparound and covers all four inputs in order.
func checksum(parts ...[]int64) uint32 {
	h := uint32(2166136261)
	for _, part := range parts {
		for _, v := range part {
			h = (h ^ uint32(v)) * 16777619
		}
	}
	return h
}

func TestExamples(t *testing.T) {
	want := []struct {
		name string
		a, b uint32
	}{
		{"fork-plus", 4210401989, 3976534469},
		{"fork-minus", 3854631621, 3976534469},
		{"ready-empty", 1567198661, 645630149},
		{"ready-arrived", 1567198661, 1509520325},
		{"opposite", 391030843, 2379011961},
		{"reuse-shared", 3161169459, 2066093809},
		{"reuse-distinct", 3161169459, 1727090721},
		{"groups-all", 1982460885, 858347221},
		{"groups-eight", 1982460885, 4084408321},
		{"groups-scaled", 3265974341, 3124695413},
	}
	data := Examples()
	if len(data) != len(want) {
		t.Fatalf("got %d cases", len(data))
	}
	for i, c := range data {
		w := want[i]
		if c.Name != w.name || c.Group == "" || c.N != 1 || c.Prefix != (c.Group == "reuse") ||
			len(c.A) != c.M*c.K || checksum(c.A) != w.a || checksum(c.B[:]...) != w.b {
			t.Fatalf("unexpected case %d: %s", i, c.Name)
		}
		for z, b := range c.B {
			if len(b) != c.K {
				t.Fatalf("%s: bad right width %d", c.Name, z)
			}
		}
		verify(t, c)
	}
}

func TestRectangular(t *testing.T) {
	rng := rand.New(rand.NewPCG(58007, 19))
	values := []int64{math.MinInt64, math.MaxInt64, -1, 0, 0, 0, 1, 2, -91}
	for k := 1; k <= 13; k++ {
		for _, n := range []int{1, 2, 4, 5, 9} {
			for _, m := range []int{1, 3, 21} {
				c := example("rect", "check", m, k)
				c.N = n
				for i := range c.A {
					c.A[i] = values[rng.IntN(len(values))]
				}
				for z := range c.B {
					b := make([]int64, n*k)
					for i := range b {
						switch z {
						case 0:
							b[i] = int64(rng.Uint64())
						case 1:
							b[i] = values[rng.IntN(len(values))]
						case 2:
							b[i] = math.MinInt64
						}
					}
					c.B[z] = b
				}
				verify(t, c)
			}
		}
	}
}

func TestZeroAndSparseGroups(t *testing.T) {
	c := example("mixed", "check", 64, 9)
	verify(t, c)
	// First dictionary can cancel, second has sparse row IDs, final
	// partial group has both zero and nonzero rows. Rotate the first
	// surviving group and end with an exactly zero product.
	for i := range c.M {
		row := c.A[i*c.K:][:c.K]
		row[0], row[1], row[8] = 1, -1, int64(i%2)
		if i%16 == 0 {
			row[4] = 3
		}
	}
	c.B[0][0], c.B[0][1], c.B[0][4] = 4, 4, 3
	c.B[1][0], c.B[1][4], c.B[1][8] = -5, -2, -8
	c.B[2][8] = 9
	c.B[3][0], c.B[3][1] = -7, -7
	verify(t, c)
	p, err := Compile("ddc4zero", c.A, c.M, c.K)
	if err != nil || len(p.groups) != 3 || len(p.groups[1].rows) != 4 {
		t.Fatal("expected sparse second dictionary")
	}
	for _, v := range []int64{1, -1, math.MinInt64} {
		row := []int64{v, -v, v, -v}
		if p.groups[0].evaluate(make([]int64, p.WorkLen(1)), row, 1) != (v != math.MinInt64) {
			t.Fatal("modular cancellation in dictionary")
		}
	}
}

func TestIDWidth(t *testing.T) {
	for _, q := range []int{255, 256, 65535, 65536} {
		a := make([]int64, q)
		for i := range a {
			a[i] = int64(i + 1)
		}
		p, err := Compile("ddc4zero", a, q, 1)
		if err != nil || p.WorkLen(1) != q+1 {
			t.Fatal("dictionary shape", q, err)
		}
		g := &p.groups[0]
		if (len(g.id8) != 0) != (q <= 255) || (len(g.id16) != 0) != (q > 255 && q <= 65535) ||
			(len(g.id32) != 0) != (q > 65535) {
			t.Fatal("ID width", q)
		}
		y := make([]int64, q)
		if err := p.Mul(y, []int64{1}, 1, make([]int64, p.WorkLen(1))); err != nil || !slices.Equal(y, a) {
			t.Fatal("ID values", q, err)
		}
	}
}
