package residual

import (
	"math"
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func must(t *testing.T, a, b []float32, m, k, n int, opts Options) *Plan {
	t.Helper()
	p, err := Prepare(a, b, m, k, n, opts)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func checkPlan(t *testing.T, p *Plan, a, b []float32, integers bool) {
	t.Helper()
	m, k, n := p.m, p.k, p.n
	x, y := make([]float32, len(a)), make([]float32, len(b))
	p.Unpack(x, y)
	same := func(v, w float32) bool { return math.Float32bits(v) == math.Float32bits(w) }
	if !slices.EqualFunc(a, x, same) || !slices.EqualFunc(b, y, same) {
		t.Fatal("input recovery changed bits")
	}
	c := make([]float32, m*n)
	first := make([]float32, len(c))
	mark := make([]uint64, p.ScratchWords()+1)
	for j := range mark {
		mark[j] = ^uint64(0)
	}
	runs, err := EncodeRuns(b, k, n)
	if err != nil {
		t.Fatal(err)
	}
	sweep := p.Intervals()
	work := sweep.NewWork()
	stream := p.Rows()
	buf := make([]float32, stream.BufferLen())
	for i, f := range []func(){
		func() { p.Mul(c) },
		func() { p.MulRuns(c, mark) },
		func() { sweep.Mul(c, work) },
		func() { p.MulMerged(c, mark[:p.MergeWords()]) },
		func() { stream.Visit(buf, mark, func(i int, row []float32) bool { copy(c[i*n:], row); return true }) },
		func() { p.MulLeft(c, b) },
		func() { runs.Mul(c, p.Left()) },
	} {
		for j := range c {
			c[j] = float32(math.NaN())
		}
		f()
		if i == 0 {
			copy(first, c)
		}
		if i >= 1 && i <= 4 && !slices.Equal(first, c) {
			t.Fatalf("run restoration differs: %v vs %v", c, first)
		}
		if mark[len(mark)-1] != ^uint64(0) {
			t.Fatal("overran scratch")
		}
		for h, v := range c {
			var ref, norm float64
			for d := range k {
				q := float64(a[h/n*k+d]) * float64(b[d*n+h%n])
				ref += q
				norm += math.Abs(q)
			}
			tol := 2e-5 * max(1, norm)
			if integers {
				tol = 0
			}
			if !(math.Abs(ref-float64(v)) <= tol) {
				t.Fatalf("%dx%dx%d method %d at %d: %g, want %g", m, k, n, i, h, v, ref)
			}
		}
		if alloc := testing.AllocsPerRun(3, f); alloc != 0 {
			t.Errorf("method %d: %g allocations", i, alloc)
		}
	}
}

func TestPaths(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, n := range []int{1, 2, 7, 31, 63, 64, 65, 127, 128, 129, 253} {
		for _, dim := range [][2]int{{1, 1}, {5, 3}, {9, 20}} {
			m, k := dim[0], dim[1]
			a, b := make([]float32, m*k), make([]float32, k*n)
			for _, u := range [][]float32{a, b} {
				for i := range u {
					if rng.IntN(3) == 0 {
						u[i] = float32(rng.IntN(21) - 10)
					}
				}
			}
			for _, s := range []Options{{}, {1, 1}, {0, 1}, {1, 0}, {3, 5}, {4, 64}, {m + 3, n + 1}} {
				p := must(t, a, b, m, k, n, s)
				checkPlan(t, p, a, b, true)
			}
		}
	}
}

func TestZeroAndRepeated(t *testing.T) {
	a := []float32{2, 3, 2, 3, 0, 0, 0, 0, 0, 0, 3, 4, 3, 4}
	b := make([]float32, 2*262)
	checkPlan(t, must(t, a, b, 7, 2, 262, Options{}), a, b, true)
	for j := range b {
		b[j] = float32(j / 89)
	}
	checkPlan(t, must(t, a, b, 7, 2, 262, Options{ColSpan: 127}), a, b, true)
}

func TestSteps(t *testing.T) {
	for _, q := range []int{1, 3, 16, 65, 512} {
		a, b := make([]float32, q*q), make([]float32, q*q)
		for i := range q {
			for j := range q {
				x := float32(1)
				if j <= i {
					x = 3
				}
				a[i*q+j] = x
				b[j*q+i] = x
			}
		}
		for _, h := range []int{1, 32, 127, q} {
			p := must(t, a, b, q, q, q, Options{h, h})
			tiles := (q + h - 1) / h
			nz := q*tiles + q - tiles
			count := q*tiles*tiles + (q-tiles)*(2*tiles+1)
			s := p.Stats()
			if s.Products != int64(count) || s.LeftNNZ != nz || s.RightNNZ != nz || s.RestoreAdds != int64(2*q*(q-tiles)) {
				t.Fatal(q, h, s)
			}
			if q > 65 && h == 1 {
				continue
			}
			c := make([]float32, q*q)
			p.MulRuns(c, make([]uint64, p.ScratchWords()))
			for i, v := range c {
				r, j := i/q+1, i%q+1
				if v != float32(q+2*r+2*j+4*min(r, j)) {
					t.Fatal(q, h, i, v)
				}
			}
		}
	}
}

func TestExactEdge(t *testing.T) {
	if exact(1, 0x1p-30) || exact(math.MaxFloat32, -math.MaxFloat32) {
		t.Fatal("rounded or overflowing difference accepted")
	}
	rng := rand.New(rand.NewPCG(177, 85))
	values := []float32{0, 1, -1, math.SmallestNonzeroFloat32, -math.SmallestNonzeroFloat32, math.MaxFloat32, -math.MaxFloat32, 0x1p-30, 1 + 0x1p-23, 0x1p-24}
	test := func(x, y float32) {
		var u, v big.Rat
		u.SetFloat64(float64(x))
		v.SetFloat64(float64(y))
		_, ok := u.Sub(&u, &v).Float32()
		if ok != exact(x, y) {
			t.Fatalf("%g - %g: expected exact=%v", x, y, ok)
		}
	}
	for _, x := range values {
		for _, y := range values {
			test(x, y)
		}
	}
	for range 10000 {
		x, y := math.Float32frombits(rng.Uint32()), math.Float32frombits(rng.Uint32())
		if math.Float32bits(x)&0x7fffffff < 0x7f800000 && math.Float32bits(y)&0x7fffffff < 0x7f800000 {
			test(x, y)
		}
	}
}

func TestExtremeAndRoundoff(t *testing.T) {
	a := []float32{1, 0x1p-30, math.SmallestNonzeroFloat32, math.MaxFloat32, -math.MaxFloat32}
	b := slices.Clone(a)
	p := must(t, a, b, 5, 1, 5, Options{})
	if p.Stats().RowLinks != 0 || p.Stats().ColLinks != 0 {
		t.Fatal("inexact difference")
	}
	x, y := make([]float32, len(a)), make([]float32, len(b))
	p.Unpack(x, y)
	if !slices.Equal(x, a) || !slices.Equal(y, b) {
		t.Fatal(x, y)
	}
	p = must(t, []float32{8388609, 8388610}, []float32{1.5}, 2, 1, 1, Options{})
	p.Mul(x[:2])
	if x[1] == float32(8388610*1.5) || math.Abs(float64(x[1])-8388610*1.5) != 1 {
		t.Fatal("did not reproduce the rounding example", x)
	}
}

func TestBadInputs(t *testing.T) {
	z := []float32{0}
	for _, d := range [][3]int{{0, 1, 1}, {1, 0, 1}, {2, 1, 1}, {-1, 1, 1}, {1, 1, math.MaxInt32}, {math.MaxInt, 2, 1}} {
		if _, err := Prepare(z, z, d[0], d[1], d[2], Options{}); err != ErrShape {
			t.Fatal(d, err)
		}
	}
	for _, v := range []float32{math.Float32frombits(1 << 31), float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		if _, err := Prepare(z, []float32{v}, 1, 1, 1, Options{}); err != ErrValue {
			t.Fatal(v, err)
		}
	}
	if _, err := Prepare(z, z, 1, 1, 1, Options{RowSpan: -1}); err != ErrOptions {
		t.Fatal(err)
	}
	p := must(t, z, []float32{1, 2}, 1, 1, 2, Options{})
	for _, f := range []func(){func() { p.Mul(nil) }, func() { p.MulLeft(nil, nil) }, func() { p.MulRuns(make([]float32, 2), nil) }, func() { p.Unpack(z, nil) }} {
		func() {
			defer func() {
				if recover() != ErrShape {
					t.Error("missing shape panic")
				}
			}()
			f()
		}()
	}
}
