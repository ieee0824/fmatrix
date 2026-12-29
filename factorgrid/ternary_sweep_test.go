package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTernarySweep(t *testing.T) {
	rng := rand.New(rand.NewPCG(284, 892))
	count := 0
	for k := 2; k <= 9; k++ {
		for r := 1; r <= k/2; r++ {
			p, err := CompileTernarySweep(k, r)
			if err != nil {
				t.Fatal(k, r, err)
			}
			masks := layerMasks(k, r)
			m := len(masks)
			if m != p.Order() || m*p.Profiles() != p.Rows() {
				t.Fatal(k, r, p)
			}
			w := make([]int64, p.WorkLen())
			for i := range w {
				w[i] = int64(rng.Uint64())
			}
			for _, width := range []int{1, 4} {
				x, y := make([]int64, m*width), make([]int64, p.Rows()*width)
				for i := range x {
					x[i] = int64(rng.Uint64())
				}
				if p.Mul(y, x, width, w[:len(w)-1]) != ErrWork || p.Mul(y[1:], x, width, w) != ErrShape || p.Mul(y, x, width, w) != nil {
					t.Fatal(k, r, width)
				}
				for c := range p.Profiles() {
					f, e := p.Profile(c)
					if e != nil {
						t.Fatal(c)
					}
					a := make([]int64, m*m)
					for i, u := range masks {
						for j, v := range masks {
							a[i*m+j] = f[bits.OnesCount(uint(u&v))]
						}
					}
					want := reference(a, x, m, m, width, false)
					if !slices.Equal(y[c*len(x):(c+1)*len(x)], want) {
						t.Fatal(k, r, c, f, width)
					}
					count += len(want)
				}
				if width == 1 {
					seen := make([]bool, m)
					cb := func(i int, row []int64) {
						if seen[i] || len(row) != p.Profiles() {
							t.Fatal(k, r, i)
						}
						seen[i] = true
						for c, v := range row {
							if v != y[c*m+i] {
								t.Fatal("borrowed row", k, r, i, c)
							}
						}
						clear(row)
					}
					if p.Visit(x, w, cb) != nil || slices.Contains(seen, false) {
						t.Fatal(k, r)
					}
				}
			}
		}
	}
	t.Log("direct outputs", count)
}

func TestTernarySweepLarge(t *testing.T) {
	if testing.Short() {
		t.Skip("full stack comparison")
	}
	const k, r = 16, 6
	p, err := CompileTernarySweep(k, r)
	if err != nil || p.Profiles() != 1093 || p.Stats().Additions != 9051780 {
		t.Fatal(err, p)
	}
	m := p.Order()
	w, x, y := make([]int64, p.WorkLen()), make([]int64, m), make([]int64, p.Rows())
	rng := rand.New(rand.NewPCG(284, 16))
	for i := range x {
		x[i] = int64(rng.Uint64())
	}
	if n := testing.AllocsPerRun(2, func() {
		if p.Mul(y, x, 1, w) != nil {
			panic("bad buffers")
		}
	}); n != 0 {
		t.Fatal(n)
	}
	tmp := make([]int64, m)
	var work []int64
	for c := range p.Profiles() {
		f, _ := p.Profile(c)
		slices.Reverse(f)
		a, err := CompileIntersection(k, f)
		if err != nil {
			t.Fatal(err)
		}
		if len(work) < a.WorkLen() {
			work = make([]int64, a.WorkLen())
		}
		if a.Mul(tmp, x, 1, work) != nil || !slices.Equal(tmp, y[c*m:(c+1)*m]) {
			t.Fatal(c, f)
		}
	}
	t.Log("outputs", p.Rows(), "work", p.WorkLen(), "kept", p.RetainedBytes())
}

func TestTernarySweepLimits(t *testing.T) {
	for _, z := range [][2]int{{0, 0}, {-1, 2}, {2, 3}, {300, 13}, {62, 30}, {271, 11}, {5000, 33}} {
		if _, err := CompileTernarySweep(z[0], z[1]); err != ErrShape {
			t.Fatal(z, err)
		}
	}
	p, _ := CompileTernarySweep(4, 2)
	if p.Visit(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	if _, err := p.Profile(p.Profiles()); err != ErrShape {
		t.Fatal("bounds")
	}
	if _, err := p.Profile(-1); err != ErrShape {
		t.Fatal("bounds")
	}
}
