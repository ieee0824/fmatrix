package ternary

import (
	"math"
	"math/rand/v2"
	"slices"
	"sync"
	"testing"
)

func values(count int, trits bool, seed uint64) []int8 {
	r := rand.New(rand.NewPCG(1168, seed+97))
	x := make([]int8, count)
	for i := range x {
		if trits {
			x[i] = int8(r.IntN(3)) - 1
		} else {
			x[i] = int8(r.Uint32())
			if i%17 == 1 {
				x[i] = -128
			}
			if i%31 == 3 {
				x[i] = 127
			}
		}
	}
	return x
}

func direct(a, b []int8, m, k, n int) []int32 {
	z := make([]int32, m*n)
	for i := range m {
		for j := range n {
			var s int64
			for h := range k {
				s += int64(a[i*k+h]) * int64(b[h*n+j])
			}
			z[i*n+j] = int32(s)
		}
	}
	return z
}

func layout(t *testing.T, p *Plan, o Options) {
	t.Helper()
	sum := 0
	if _, ok := p.Tile(-1); ok {
		t.Fatal("negative index")
	}
	if _, ok := p.Tile(p.Tiles()); ok {
		t.Fatal("tail index")
	}
	for i := range p.Tiles() {
		info, ok := p.Tile(i)
		if !ok || info.Method == "" || info.Rows < 1 || info.Columns < 1 || info.Row+info.Rows > p.m || info.Column+info.Columns > p.k || info.TableBytes > 4096 ||
			(o.TableBytes != 0 && info.TableBytes > o.TableBytes) {
			t.Fatal(i, info)
		}
		if o.Strategy != Pooled && info.Bytes > info.Rows*((info.Columns+3)/4) {
			t.Fatal("local cap", i, info)
		}
		sum += info.Bytes
	}
	if p.Bytes() != sum || sum > p.m*((p.k+3)/4) {
		t.Fatal("budget", sum, p.Bytes(), p.m, p.k)
	}
	cost, lower, exact := p.Objective()
	if cost < lower || lower < 0 || exact && cost != lower {
		t.Fatal("bound", cost, lower, exact)
	}
}

// Exercise both the packed and gathered B paths and poison every buffer.
// Input and output are offset by one element to force fallback alignment paths.
func product(t *testing.T, p *Plan, a []int8, n int) {
	t.Helper()
	b0 := values(p.k*n+2, false, uint64(n))
	orig := slices.Clone(b0)
	b := b0[1 : len(b0)-1]
	want := direct(a, b, p.m, p.k, n)
	z := make([]int32, p.m*n+2)
	for i := range z {
		z[i] = 0x7fedcba9
	}
	d := z[1 : len(z)-1]
	s, e := p.Sizes(n)
	if e != nil {
		t.Fatal(e)
	}
	work := s.Make()
	for i := range work.Right {
		work.Right[i] = -123
	}
	for i := range work.Table {
		work.Table[i] = 0x98765432
	}
	for i := range work.Output {
		work.Output[i] = -654321
	}
	for repeat := range 2 {
		if e := p.Mul(d, b, n, work); e != nil {
			t.Fatal(p.m, p.k, n, e)
		}
		if z[0] != 0x7fedcba9 || z[len(z)-1] != 0x7fedcba9 || !slices.Equal(b0, orig) {
			t.Fatal("clobber")
		}
		for i, x := range want {
			if d[i] != x {
				t.Fatalf("strategy %d m,k,n=%d,%d,%d repeat %d output %d got %d want %d", p.strategy, p.m, p.k, n, repeat, i, d[i], x)
			}
		}
	}
}

func TestShapes(t *testing.T) {
	for _, tc := range [][2]int{{1, 1}, {3, 3}, {4, 4}, {7, 31}, {8, 32}, {11, 63}, {29, 97}, {3, 127}, {1, 128}, {9, 128},
		{7, 129}, {8, 138}, {9, 255}, {17, 256}, {23, 257}, {33, 387}, {1, 641}, {4097, 129}} {
		m, k := tc[0], tc[1]
		a := values(m*k, true, uint64(k+997*m))
		for _, mode := range []Strategy{Auto, Vector, VectorAdd, Fixed, Reuse, Pooled} {
			if m >= 4096 && (mode == Reuse || mode == Pooled) {
				continue
			}
			for _, cap := range []int{2048, 4096} {
				rows := 8
				if m >= 4096 {
					rows = 4096
				}
				o := Options{Strategy: mode, Rows: rows, TableBytes: cap, Frontier: 3}
				x := slices.Clone(a)
				p, e := Pack(x, m, k, o)
				if e != nil {
					t.Fatal(tc, mode, cap, e)
				}
				if !slices.Equal(a, x) {
					t.Fatal("pack changed left")
				}
				clear(x)
				layout(t, p, o)
				for _, n := range []int{1, 2, 3, 4, 5, 6, 8, 10, 11} {
					product(t, p, a, n)
				}
			}
		}
	}
}

func TestZerosAndSigns(t *testing.T) {
	for _, mode := range []Strategy{Auto, Fixed, Reuse, Pooled} {
		for _, k := range []int{3, 128, 129, 256, 257} {
			m := 19
			for kind := range 5 {
				a := make([]int8, m*k)
				for i := range a {
					j := i % k
					if kind == 0 || kind == 1 && j < 128 || kind == 2 && j >= 128 || kind == 3 && i/k < 9 {
						continue
					}
					a[i] = 1
					if i*7%5 < 2 {
						a[i] = -1
					}
				}
				o := Options{Strategy: mode, Rows: 9}
				p, e := Pack(a, m, k, o)
				if e != nil {
					t.Fatal(mode, k, kind, e)
				}
				layout(t, p, o)
				if kind == 0 && p.Bytes() != 0 {
					t.Fatal("zero storage")
				}
				for _, n := range []int{1, 2, 4, 6, 9, 10} {
					product(t, p, a, n)
				}
			}
		}
	}
}

func TestFullPanels(t *testing.T) {
	for _, m := range []int{1, 31, 63, 64, 127, 256, 257, 264, 511, 4096} {
		a := values(m*128, true, uint64(m))
		for variant := range 3 {
			for _, cap := range []int{2048, 4096} {
				o := Options{Strategy: Fixed, TableBytes: cap}
				p, e := Pack(a, m, 128, o)
				if e != nil {
					t.Fatal(m, cap, variant, e)
				}
				layout(t, p, o)
				product(t, p, a, 4)
				product(t, p, a, 7)
			}
			for i, v := range a {
				if variant == 0 && v == 0 {
					a[i] = 1
				}
				if variant == 1 && i%11 > 0 {
					a[i] = 0
				}
			}
		}
	}
}

func TestRejectBeforeWrite(t *testing.T) {
	a := values(5*129, true, 71)
	for _, o := range []Options{{Rows: -1}, {Rows: 4097}, {TableBytes: 512}, {Frontier: -1}, {Strategy: 55}} {
		if _, e := Pack(a, 5, 129, o); e != ErrShape {
			t.Fatal(o, e)
		}
	}
	for _, s := range [][2]int{{-1, -1}, {0, 0}, {0, 129}, {5, 0}, {5, -129}, {1, MaxInner + 1}, {math.MaxInt, 2}, {5, 127}} {
		if _, e := Pack(a, s[0], s[1], Options{}); e != ErrShape {
			t.Fatal(s, e)
		}
	}
	for _, x := range []int8{-128, -2, 2, 127} {
		b := slices.Clone(a)
		b[len(b)-1] = x
		if _, e := Pack(b, 5, 129, Options{}); e != ErrValue {
			t.Fatal(e)
		}
	}
	p, e := Pack(a, 5, 129, Options{Strategy: Fixed})
	if e != nil {
		t.Fatal(e)
	}
	if _, e = (*Plan)(nil).Sizes(4); e != ErrShape {
		t.Fatal("nil plan")
	}
	if _, e = (&Plan{}).Sizes(4); e != ErrShape {
		t.Fatal("empty plan")
	}
	s, _ := p.Sizes(3)
	w := s.Make()
	if min(s.Right, s.Table, s.Output) <= 0 {
		t.Fatal("incomplete test")
	}
	b, d := make([]int8, 3*129), make([]int32, 15)
	for i := range d {
		d[i] = -76
	}
	reject := func(z []int32, b []int8, n int, w Workspace) {
		t.Helper()
		if e := p.Mul(z, b, n, w); e != ErrShape {
			t.Fatal(e)
		}
		for _, x := range d {
			if x != -76 {
				t.Fatal("modified on error")
			}
		}
	}
	for _, n := range []int{0, -1, math.MaxInt, math.MaxInt / 4} {
		reject(d, b, n, w)
	}
	reject(d[:14], b, 3, w)
	reject(d, b[:len(b)-1], 3, w)
	v := w
	v.Output = v.Output[:s.Output-1]
	reject(d, b, 3, v)
	v = w
	v.Right = v.Right[:s.Right-1]
	reject(d, b, 3, v)
	v = w
	v.Table = v.Table[:s.Table-1]
	reject(d, b, 3, v)
}

func TestNoAllocations(t *testing.T) {
	for _, mode := range []Strategy{Auto, Fixed, Vector, VectorAdd, Reuse, Pooled} {
		for _, k := range []int{128, 260} {
			a := values(24*k, true, 132)
			p, e := Pack(a, 24, k, Options{Strategy: mode})
			if e != nil {
				t.Fatal(e)
			}
			for _, n := range []int{1, 4, 9} {
				s, _ := p.Sizes(n)
				if k == 128 && n == 4 && (s.Right != 0 || s.Output != 0) {
					t.Fatal("direct path", s)
				}
				w := s.Make()
				d, b := make([]int32, 24*n), values(k*n, false, 141)
				if v := testing.AllocsPerRun(8, func() {
					if p.Mul(d, b, n, w) != nil {
						panic("mul")
					}
				}); v != 0 {
					t.Fatal(mode, k, n, v)
				}
			}
		}
	}
}

func TestConcurrentUse(t *testing.T) {
	const m, k = 129, 259
	a := values(m*k, true, 123)
	p, e := Pack(a, m, k, Options{Strategy: Pooled, Rows: 64})
	if e != nil {
		t.Fatal(e)
	}
	var wg sync.WaitGroup
	for _, n := range []int{1, 3, 4, 9} {
		wg.Go(func() {
			s, _ := p.Sizes(n)
			w := s.Make()
			d, b := make([]int32, m*n), values(k*n, false, uint64(n))
			if p.Mul(d, b, n, w) != nil || !slices.Equal(d, direct(a, b, m, k, n)) {
				t.Errorf("n=%d", n)
			}
		})
	}
	wg.Wait()
}
