package factorgrid

import (
	"math/rand/v2"
	"testing"
)

func TestCenterContinuation(t *testing.T) {
	rng := rand.New(rand.NewPCG(119, 935))
	for trial := range 180 {
		upper := rng.IntN(65)
		f := make([]int64, rng.IntN(65)+1)
		for i := range f {
			f[i] = int64(rng.Uint64())
		}
		g, d := centerContinuation(f, upper)
		for i := 0; i <= upper; i++ {
			v := int64(0)
			if i < len(f) {
				v = f[i]
			}
			if g[64+i] != v {
				t.Fatal("continuation", i, upper, g[64+i], v)
			}
		}
		for h := 0; h < d; h++ {
			for i := 0; i < 128-h; i++ {
				g[i] = g[i+1] - g[i]
			}
		}
		if d > 0 && g[0] == 0 {
			t.Fatal("overestimate", d)
		}
		for i := 1; i < 129-d; i++ {
			if g[i] != g[0] {
				t.Fatal("degree", trial, d, i)
			}
		}
	}
}

func TestCenterNewton(t *testing.T) {
	for i, e := range centerSamples(380) {
		a := e.compile(t, CenterBundle)
		b := e.compile(t, CenterNewton)
		if b.CutPrice() > a.CutPrice() {
			t.Fatal("cost", i, a.CutPrice(), b.CutPrice())
		}
	}
	e := centerMixed()
	for d := 0; d <= 4; d++ {
		for i := range e.f {
			e.f[i] = 3
			for range d {
				e.f[i] *= int64(i + 7)
			}
		}
		p := e.compile(t, CenterNewton)
		if d == 0 && p.CutPrice() != uint64(len(e.y)) {
			t.Fatal("constant", p.CutPrice())
		}
		t.Log("degree, model, counts", d, p.CutPrice(), p.Stats())
	}
}

func TestCenterLongShifts(t *testing.T) {
	// Test the combination of negative starting indices, non-unit
	// shifts on both sides and an attainable secondary degree cap.
	var masks = []uint64{0x3, 0x1c, 0x3e0, 0x7c00, 0xff8000, 0xffffffff00000000}
	for _, p := range []uint64{0, ^uint64(0), 0x7c1f, 0x1ff8003} {
		for _, q := range []uint64{0, ^uint64(0), 0x3e3} {
			e := centerExample{p: p, q: q, f: make([]int64, 65)}
			for i := 0; i < 1<<len(masks); i++ {
				var a uint64
				for j, w := range masks {
					if i>>j&1 != 0 {
						a |= w
					}
				}
				e.x = append(e.x, a^p)
				e.y = append(e.y, a^q)
			}
			for d := range 4 {
				for i := range e.f {
					e.f[i] = 1<<61 + 3
					for range d {
						e.f[i] *= int64(i - 5)
					}
				}
				e.compile(t, CenterNewton)
			}
		}
	}
}
