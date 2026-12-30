package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func TestCenterBundle(t *testing.T) {
	a := []uint64{0, 3, 4}
	e := centerExample{a, a, 0, 0, centerProfile()}
	u, v := e.compile(t, CenterCut), e.compile(t, CenterBundle)
	if u.CutPrice() != 9 || v.CutPrice() != 7 {
		t.Fatal(u.CutPrice(), v.CutPrice())
	}
	// The common pair at 0 and 1 has opposite signs. Drop both masks.
	e = centerExample{[]uint64{1, 2}, []uint64{0, 3}, 1, 0, []int64{11, -3}}
	c, err := startCenter(e.x, e.y, e.p, e.q, e.f, CenterLimits{})
	if err != nil {
		t.Fatal(err)
	}
	c.bundle()
	if centerSupport(c.rows)|centerSupport(c.cols) != 0 {
		t.Fatal("cancellation")
	}
	e.compile(t, CenterBundle)
	for _, p := range []uint64{0, ^uint64(0), 1, 1 << 63, 0x5555555555555555} {
		f := centerProfile()
		a := []uint64{0, ^uint64(0)}
		e = centerExample{a, a, p, 0, f}
		e.compile(t, CenterBundle)
	}
}

func TestCenterBundleRandom(t *testing.T) {
	rng := rand.New(rand.NewPCG(654, 824))
	for trial := range 384 {
		// Repeat individual coordinates on random bit positions, allowing
		// arbitrary centers within each cluster, and inject duplicate rows.
		var sets [8]uint64
		n := 1 + rng.IntN(len(sets))
		for bit := range 64 {
			sets[rng.IntN(n)] |= uint64(1) << bit
		}
		mk := func(center uint64) []uint64 {
			z := make([]uint64, 2+rng.IntN(30))
			for i := range z {
				mask := rng.Uint64()
				z[i] = center
				for j, r := range sets {
					if mask>>j&1 != 0 {
						z[i] ^= r
					}
				}
			}
			return z
		}
		p, q := rng.Uint64(), rng.Uint64()
		f := make([]int64, 1+rng.IntN(65))
		for i := range f {
			f[i] = int64(rng.Uint64())
		}
		e := centerExample{mk(p), mk(q), p, q, f}
		a, b := e.compile(t, CenterCut), e.compile(t, CenterBundle)
		if b.CutPrice() > a.CutPrice() {
			t.Fatal("price", trial, a.CutPrice(), b.CutPrice())
		}
	}
}

func TestCenterDeleteBit(t *testing.T) {
	if testing.Short() {
		t.Skip("all 3-coordinate families")
	}
	const width = 3
	family := func(code int) []centerLabel {
		var z []centerLabel
		for code != 0 {
			i := bits.TrailingZeros(uint(code))
			z = append(z, centerLabel{mask: uint64(i)})
			code &= code - 1
		}
		return z
	}
	runs, lower := 0, 0
	check := func(x, y []centerLabel) {
		before := slowCenterCost(x, y)
		for bit := range width {
			mask := ^(uint64(1) << bit)
			u, v := make([]centerLabel, len(x)), make([]centerLabel, len(y))
			copy(u, x)
			copy(v, y)
			for i := range u {
				u[i].mask &= mask
			}
			for i := range v {
				v[i].mask &= mask
			}
			after := slowCenterCost(u, v)
			if after > before {
				t.Fatal(x, y, bit, before, after)
			}
			if after < before {
				lower++
			}
			runs++
		}
	}
	for i := 1; i < 256; i++ {
		for j := 1; j < 256; j++ {
			check(family(i), family(j))
		}
	}
	seed := uint32(28765)
	next := func() int { seed = 1664525*seed + 1013904223; return int(seed >> 3) }
	side := func() []centerLabel {
		z := make([]centerLabel, 1+next()%9)
		for i := range z {
			v := next() % 24
			z[i] = centerLabel{mask: uint64(v & 7), offset: v >> 3}
		}
		return z
	}
	for range 10000 {
		check(side(), side())
	}
	t.Log("deletions, lower prices, equal prices", runs, lower, runs-lower)
	if runs != 225075 || lower != 191836 {
		t.Fatal(runs, lower)
	}
}
