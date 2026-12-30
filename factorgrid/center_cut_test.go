package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// Independent recursion: project again at every skip. No pruning, no
// cached routing, no sorting. The selected input/output counts are
// taken before folding the child.
func slowCenterCost(x, y []centerLabel) int64 {
	active := centerSupport(x) & centerSupport(y)
	fold := func(in []centerLabel) []centerLabel {
		seen := make(map[centerLabel]bool)
		var out []centerLabel
		for _, u := range in {
			u.mask &= active
			u.value = 0
			if !seen[u] {
				seen[u] = true
				out = append(out, u)
			}
		}
		return out
	}
	a, b := fold(x), fold(y)
	cost := int64(2*len(a)*len(b) - len(a) - len(b))
	if active == 0 {
		return cost
	}
	first := active & -active
	split := func(in []centerLabel) []centerLabel {
		var s []centerLabel
		for i := range in {
			present := in[i].mask&first != 0
			in[i].mask &^= first
			if present {
				s = append(s, in[i])
			}
		}
		return s
	}
	r, s := split(a), split(b)
	return min(cost, slowCenterCost(a, b)+int64(len(r)+len(s))+slowCenterCost(r, s))
}

func TestCenterCutSearch(t *testing.T) {
	for _, e := range centerSamples(512) {
		p := e.compile(t, CenterCut)
		c, err := startCenter(e.x, e.y, e.p, e.q, e.f, CenterLimits{})
		if err != nil {
			t.Fatal(err)
		}
		optimum := int64(len(e.y)) + slowCenterCost(c.rows, c.cols)
		s := p.Stats()
		if int64(p.CutPrice()) != optimum || int64(s.Multiplies+s.Additions) > optimum {
			t.Fatal(e, p.CutPrice(), optimum, s)
		}
		limits := p.Compiled()
		if _, err := CompileCentered(e.x, e.y, e.p, e.q, e.f, CenterCut, limits); err != nil {
			t.Fatal("limit", err)
		}
		limits.Visits--
		if _, err := CompileCentered(e.x, e.y, e.p, e.q, e.f, CenterCut, limits); err != ErrCenterLimit {
			t.Fatal("short", err)
		}
	}
}

func centerMixed() centerExample {
	e := centerExample{x: []uint64{4095, 4094, 4093, 1331}, y: []uint64{3071, 2047, 1535, 3003}, p: 0xa55, q: 0x98e}
	for i := range 52 {
		v := uint64(1) << (12 + i)
		e.x = append(e.x, v, v|(uint64(1)<<(12+(i+1)%52)))
		e.y = append(e.y, v, v|(uint64(1)<<(12+(i+3)%52)))
	}
	for i := range e.x {
		e.x[i] ^= e.p
		e.y[i] ^= e.q
	}
	e.f = make([]int64, 65)
	rng := rand.New(rand.NewPCG(11, 303))
	for i := range e.f {
		e.f[i] = int64(rng.Uint64())
	}
	return e
}

func TestCenterCutMixed(t *testing.T) {
	e := centerMixed()
	p := e.compile(t, CenterCut)
	if p.CutPrice() != 507 {
		t.Fatal("model", p.CutPrice())
	}
	t.Log("counts after simplification", p.Stats(), p.TransposeStats(), p.WorkLen(), p.Compiled())
	for i := range e.x {
		e.x[i] = bits.Reverse64(e.x[i])
		e.y[i] = bits.Reverse64(e.y[i])
	}
	e.p, e.q = bits.Reverse64(e.p), bits.Reverse64(e.q)
	e.compile(t, CenterCut)
}

func TestCenterCutWitnesses(t *testing.T) {
	for _, v := range []struct {
		x, y []uint64
		want uint64
	}{
		{[]uint64{0, 3, 4}, []uint64{0, 3, 4}, 9},
		{[]uint64{0, 2, 3}, []uint64{2, 3}, 5},
		{[]uint64{0, 1, 3}, []uint64{1, 3}, 9},
		{[]uint64{2, 3}, []uint64{2, 3}, 4},
		{[]uint64{0, 3}, []uint64{1, 2}, 6},
		{[]uint64{^uint64(0)}, centerBall(0), 129},
	} {
		e := centerExample{v.x, v.y, 0, 0, centerProfile()}
		p := e.compile(t, CenterCut)
		if p.CutPrice() != v.want {
			t.Fatal(v, p.CutPrice())
		}
		s := p.Stats()
		if uint64(s.Multiplies+s.Additions) != v.want {
			t.Fatal(v, s)
		}
	}
}
