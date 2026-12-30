package blockstar

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func direct(a, b []int64, m, k, n int) []int64 {
	z := make([]int64, m*n)
	for i := range m {
		for j := range k {
			for x := range n {
				z[i*n+x] += a[i*k+j] * b[j*n+x]
			}
		}
	}
	return z
}

// Brute force every choice of direction. For each assignment,
// count kernel and vector arithmetic independently of the cut.
func minimum(g Grid, p Options) uint64 {
	m, a := uint64(p.Multiply), uint64(p.Add)
	if m+a == 0 {
		m, a = 1, 1
	}
	h, w := uint64(g.Height), uint64(g.Width)
	best := uint64(math.MaxUint64)
	active := make(map[int]bool)
	for _, e := range g.Blocks {
		active[e.Row] = true
	}
	u, v := make(map[[3]int]bool), make(map[[3]int]bool)
	for mask := 0; mask < 1<<len(g.Blocks); mask++ {
		clear(u)
		clear(v)
		var times uint64
		for j, e := range g.Blocks {
			if mask&(1<<j) != 0 {
				u[[3]int{e.Kind, e.Row, e.Output}] = true
				if e.Scale != 1 && e.Scale != -1 {
					times += w
				}
			} else {
				v[[3]int{e.Kind, e.Col, e.Input}] = true
				if e.Scale != 1 && e.Scale != -1 {
					times += h
				}
			}
		}
		applications := uint64(len(u) + len(v))
		in := bits.OnesCount(uint(mask))
		pre := w * uint64(in-len(u))
		post := h * uint64(len(u)+len(g.Blocks)-in-len(active))
		times += h * w * applications
		sum := applications*h*(w-1) + pre + post
		best = min(best, times*m+sum*a)
	}
	return best
}

func check(t *testing.T, rng *rand.Rand, g Grid, p *Matrix, a []int64) {
	t.Helper()
	for _, n := range []int{1, 5} {
		rhs := make([]int64, g.Cols*n)
		for i := range rhs {
			rhs[i] = int64(rng.Uint64())
		}
		want := direct(a, rhs, g.Rows, g.Cols, n)
		dst := make([]int64, len(want))
		for _, tile := range []int{1, 2, n} {
			work := make([]int64, p.WorkLen(tile))
			for j := range work {
				work[j] = -713
			}
			for j := range dst {
				dst[j] = 31
			}
			err := p.Mul(dst, rhs, n, work)
			if err != nil || !slices.Equal(dst, want) {
				t.Fatal("product", g, n, tile, err, want, dst)
			}
		}
	}
}

func TestCut(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 90))
	extra := rand.New(rand.NewPCG(20261229, 93)) // keep the original case stream
	var cases, mixed int
	for trial := range 850 {
		h, w := 1+rng.IntN(6), 1+rng.IntN(6)
		r, c := 1+rng.IntN(4), 1+rng.IntN(3)
		m, k := h*r, w*c
		a := make([]int64, m*k)
		patterns := make([]int64, 2*h*w)
		for i := range patterns {
			patterns[i] = int64(rng.IntN(27) - 13)
		}
		for i := range r {
			for j := range c {
				b := int64(rng.IntN(5) - 2)
				kind := rng.IntN(2)
				flip, slide := false, 0
				if trial%3 == 1 {
					flip = rng.IntN(2) == 1
					slide = rng.IntN(h)
				}
				for u := range h {
					y := (u + slide) % h
					for v := range w {
						z := v
						if flip {
							z = w - 1 - v
						}
						x := b * patterns[(kind*h+y)*w+z]
						if flip && u == 0 {
							x = -x
						}
						a[(i*h+u)*k+j*w+v] = x
					}
				}
			}
		}

		for _, x := range []Extract{{}, {true, false}, {true, true}, {false, true}} {
			g, err := Decompose(a, m, k, h, w, x)
			if err != nil {
				t.Fatal(err)
			}
			opt := Options{Multiply: uint32(rng.IntN(5)), Add: uint32(rng.IntN(5))}
			want := minimum(g, opt)
			for _, kind := range []Rule{Mixed, Separate, RowsOnly, ColsOnly, PerKind, Degree, Peel} {
				opt.Rule = kind
				plan, stats, err := g.Compile(opt)
				if err != nil || stats.Cost < want || kind == Mixed && stats.Cost != want {
					t.Fatal(err, g, opt, stats, want)
				}
				if kind == Mixed {
					cases++
					if stats.Applications() < min(stats.LeftEndpoints, stats.RightEndpoints) {
						mixed++
					}
				}
				draws := rng
				if kind > Separate {
					draws = extra
				}
				check(t, draws, g, plan, a)
			}
		}
	}
	if mixed == 0 {
		t.Fatal("no strict improvements")
	}
	t.Log("assignment optima", cases, "fewer applications than one-sided", mixed)
}

func TestExtreme(t *testing.T) {
	rng := rand.New(rand.NewPCG(9042, 20261229))
	values := []int64{math.MinInt64, math.MaxInt64, -1, 0, 1, 17, -9, 0}
	for _, x := range []Extract{{true, true}, {true, false}, {false, true}} {
		for _, h := range []int{1, 2, 4} {
			for _, w := range []int{1, 2, 4} {
				a := make([]int64, 16)
				for i := range a {
					a[i] = values[rng.IntN(len(values))]
				}
				a[0] = math.MinInt64
				g, err := Decompose(a, 4, 4, h, w, x)
				if err != nil {
					t.Fatal(err)
				}
				plan, _, err := g.Compile(Options{})
				if err != nil {
					t.Fatal(err)
				}
				clear(g.Patterns)
				clear(g.Inputs)
				clear(g.Outputs)
				clear(g.Blocks)
				check(t, rng, g, plan, a)
			}
		}
	}
}

func TestContracts(t *testing.T) {
	a := make([]int64, 16)
	if _, err := Decompose(a, 4, 4, 3, 2, Extract{}); err != ErrShape {
		t.Fatal(err)
	}
	g, _ := Decompose(a, 4, 4, 2, 2, Extract{})
	p, _, err := g.Compile(Options{})
	dst := []int64{1, 2, 3, 4}
	if err != nil || p.WorkLen(1) != 0 || p.Mul(dst, a[:4], 1, nil) != nil || !slices.Equal(dst, a[:4]) {
		t.Fatal(p, err, dst)
	}
	a[0], a[5], a[15] = 1, 2, 3
	g, _ = Decompose(a, 4, 4, 2, 2, Extract{true, true})
	p, _, err = g.Compile(Options{})
	if err != nil || p.WorkLen(1) != 4 || p.WorkLen(math.MaxInt) != -1 {
		t.Fatal(err, p)
	}
	b := []int64{3, 2, 4, 1}
	work := make([]int64, 4)
	if p.Mul(dst, b, 1, work[:3]) != ErrWork || p.Mul(dst, b, 2, work) != ErrShape {
		t.Fatal("bounds")
	}
	if testing.AllocsPerRun(100, func() {
		if p.Mul(dst, b, 1, work) != nil {
			panic("mul")
		}
	}) != 0 {
		t.Fatal("allocations")
	}
	bad := g
	bad.Blocks = append(slices.Clone(g.Blocks), g.Blocks[0])
	if _, _, err := bad.Compile(Options{}); err != ErrShape {
		t.Fatal(err)
	}
	bad = g
	bad.Outputs = []int32{2, -2}
	if _, _, err := bad.Compile(Options{}); err != ErrMap {
		t.Fatal(err)
	}
	bad.Inputs = []int32{1, math.MinInt32}
	bad.Outputs = g.Outputs
	if _, _, err := bad.Compile(Options{}); err != ErrMap {
		t.Fatal(err)
	}
}
