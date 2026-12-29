package tritcarry

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestCoverLayout(t *testing.T) {
	var holes []int
	for m := 18; m <= 65536; m++ {
		spans, ok := coverLayout(m)
		cap := 16*(m/18) + m%18 // units of k/4 bytes
		if !ok {
			if m >= 62 || 10*(cap/8) >= m {
				t.Fatal("missed cover", m)
			}
			holes = append(holes, m)
			continue
		}
		a, b := spans[0], spans[1]
		if a.first != 0 || a.rows <= 0 || a.rows > m || b.first < 0 || b.rows < 0 || b.rows == 0 && a.rows != m || b.rows != 0 && b.first+b.rows != m || b.first > a.rows {
			t.Fatal("gap", m, spans)
		}
		repeat := a.rows + b.rows - m
		x, y := 0, 0
		for _, s := range spans {
			if s.nine {
				if s.rows%18 != 0 {
					t.Fatal("bad nine group", m)
				}
				x += s.rows / 18
			} else {
				if s.rows%10 != 0 {
					t.Fatal("bad five group", m)
				}
				y += s.rows / 10
			}
		}
		if repeat < 0 || repeat > 2 || x < m/18-4 || y > 8 || 16*x+8*y > cap || a.units()+b.units() != 2*x+y {
			t.Fatal("cover", m, x, y, repeat)
		}
		// Independent search, including covers with unused capacity.
		if m <= 1024 {
			for u := 0; 16*u <= cap; u++ {
				for v := 0; 16*u+8*v <= cap; v++ {
					if 18*u+10*v >= m && (u > x || u == x && v < y) {
						t.Fatal("dominated", m, x, y, u, v)
					}
				}
			}
		}
		if m >= 62 {
			f, _ := coverLayout(m + 18)
			if f[0].units()+f[1].units() != a.units()+b.units()+2 {
				t.Fatal("period", m)
			}
		}
	}
	if !slices.Equal(holes, []int{21, 22, 23, 24, 25, 31, 32, 33, 41, 42, 43, 51, 61}) {
		t.Fatal(holes)
	}
}

func TestCoverProducts(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 901))
	var shapes [][2]int
	for m := 1; m <= 110; m++ {
		shapes = append(shapes, [2]int{m, 128})
	}
	shapes = append(shapes, [2]int{35, 1024}, [2]int{79, 1024}, [2]int{239, 4096}, [2]int{721, 256}, [2]int{37, MaxInner})
	for _, s := range shapes {
		m, k := s[0], s[1]
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8(rng.Uint32N(3)) - 1
			if i < k {
				a[i] = -1
			} else if i >= len(a)-k {
				a[i] = 1
			}
		}
		orig := slices.Clone(a)
		p, err := PackCover(a, m, k)
		if err != nil || !slices.Equal(a, orig) {
			t.Fatal(m, k, err)
		}
		clear(a)
		if p.Bytes() != p.BackingBytes() || p.Bytes() > (m/18)*4*k+(m%18)*k/4 {
			t.Fatal("left bytes", m, k, p.Bytes())
		}
		if m >= 62 && p.fallback != nil {
			t.Fatal("unexpected tail", m, k)
		}
		for _, n := range []int{1, 2, 4} {
			work := 0
			if n == 4 && m >= 18 {
				work = 4 * k
			}
			if p.WorkLen(n) != work {
				t.Fatal("work", m, k, n)
			}
			out := make([]int32, m*n+2)
			w := make([]int8, work+2)
			b := make([]int8, n*k)
			for i := range b {
				b[i] = int8(rng.Uint32())
				if i%n == 0 && k == MaxInner {
					b[i] = -128
				}
			}
			if k != MaxInner {
				b[0] = -128
			}
			b[len(b)-1] = 127
			origB := slices.Clone(b)
			want := make([]int32, m*n)
			for i := range m {
				for j := range n {
					var v int64
					for t := range k {
						v += int64(orig[i*k+t]) * int64(b[t*n+j])
					}
					want[i*n+j] = int32(v)
				}
			}
			for range 2 {
				for i := range out {
					out[i] = math.MaxInt32
				}
				w[0], w[len(w)-1] = 37, -9
				if e := p.Mul(out[1:len(out)-1], b, n, w[1:len(w)-1]); e != nil {
					t.Fatal(m, k, n, e)
				}
				if out[0] != math.MaxInt32 || out[len(out)-1] != math.MaxInt32 || w[0] != 37 || w[len(w)-1] != -9 || !slices.Equal(b, origB) {
					t.Fatal("guard", m, k, n)
				}
				if !slices.Equal(out[1:len(out)-1], want) {
					t.Fatal("wrong output", m, k, n, p.spans)
				}
			}
		}
	}
}

func TestCoverErrorsAndAllocation(t *testing.T) {
	for _, m := range []int{1, 17, 18, 21, 35, 37, 61, 69, 72, 80, 89, 240} {
		a := make([]int8, m*128)
		for _, j := range []int{0, len(a) / 2, len(a) - 1} {
			a[j] = -128
			if _, e := PackCover(a, m, 128); e != ErrTrit {
				t.Fatal(m, j, e)
			}
			a[j] = 0
		}
		p, e := PackCover(a, m, 128)
		if e != nil {
			t.Fatal(e)
		}
		for _, n := range []int{1, 2, 4} {
			dst := make([]int32, m*n)
			b := make([]int8, n*128)
			w := make([]int8, p.WorkLen(n))
			if p.Mul(dst[1:], b, n, w) != ErrShape || p.Mul(dst, b[1:], n, w) != ErrShape || p.Mul(dst, b, 3, w) != ErrShape || len(w) > 0 && p.Mul(dst, b, n, w[1:]) != ErrShape {
				t.Fatal(m, n)
			}
			if got := testing.AllocsPerRun(3, func() {
				if p.Mul(dst, b, n, w) != nil {
					panic("product")
				}
			}); got != 0 {
				t.Fatal("allocation", m, n, got)
			}
		}
	}
	for _, s := range [][2]int{{0, 128}, {18, 0}, {18, 32}, {18, 192}, {18, MaxInner + 128}, {math.MaxInt, 128}, {18, 128}} {
		if _, e := PackCover(nil, s[0], s[1]); e != ErrShape {
			t.Fatal(s, e)
		}
	}
	if (*CoverPlan)(nil).Mul(nil, nil, 4, nil) != ErrShape || (&CoverPlan{}).Mul(nil, nil, 1, nil) != ErrShape {
		t.Fatal("invalid plan")
	}
}
