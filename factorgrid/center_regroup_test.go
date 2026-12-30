package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// Recompute memberships by a quadratic pair comparison instead of
// repeated partition refinement. Every skip and take is independent.
func regroupExhaust(x, y []centerLabel, weights [64]int) int64 {
	active := centerSupport(x) & centerSupport(y)
	var keep uint64
	for bitsLeft := active; bitsLeft != 0; bitsLeft &= bitsLeft - 1 {
		i := bits.TrailingZeros64(bitsLeft)
		keep |= uint64(1) << i
		earlier := keep &^ (uint64(1) << i)
	leader:
		for m := earlier; m != 0; m &= m - 1 {
			j := bits.TrailingZeros64(m)
			for _, side := range [][]centerLabel{x, y} {
				for _, v := range side {
					if (v.mask>>i^v.mask>>j)&1 != 0 {
						continue leader
					}
				}
			}
			weights[j] += weights[i]
			keep &^= uint64(1) << i
			break
		}
	}
	for m := keep; m != 0; m &= m - 1 {
		if weights[bits.TrailingZeros64(m)] == 0 {
			keep &^= m & -m
		}
	}
	fold := func(z []centerLabel) []centerLabel {
		var out []centerLabel
		seen := make(map[centerLabel]bool)
		for _, v := range z {
			v.mask &= keep
			v.value = 0
			if !seen[v] {
				out = append(out, v)
				seen[v] = true
			}
		}
		return out
	}
	x, y = fold(x), fold(y)
	best := centerExcess(len(x), len(y))
	if keep == 0 {
		return best
	}
	bit := keep & -keep
	take := func(z []centerLabel) []centerLabel {
		var out []centerLabel
		for i := range z {
			if z[i].mask&bit != 0 {
				z[i].mask &^= bit
				out = append(out, z[i])
			}
		}
		return out
	}
	a, b := take(x), take(y)
	return min(best, regroupExhaust(x, y, weights)+int64(len(a)+len(b))+regroupExhaust(a, b, weights))
}

func TestCenterRegroup(t *testing.T) {
	for _, e := range centerSamples(288) {
		p := e.compile(t, CenterRegroup)
		c, err := startCenter(e.x, e.y, e.p, e.q, e.f, CenterLimits{})
		if err != nil {
			t.Fatal(err)
		}
		var weights [64]int
		for j := range weights {
			weights[j] = c.shift(uint64(1) << j)
		}
		want := regroupExhaust(c.rows, c.cols, weights) + int64(len(e.y))
		if uint64(want) != p.CutPrice() {
			t.Fatal(e, p.CutPrice(), want)
		}
		a := e.compile(t, CenterBundle)
		if a.CutPrice() < p.CutPrice() {
			t.Fatal("regression", a.CutPrice(), p.CutPrice())
		}
	}
}

func TestCenterChildCollapse(t *testing.T) {
	a := centerExample{[]uint64{0, 1, 7}, []uint64{1, 4, 7}, 0, 0, centerProfile()}
	for i, e := range []centerExample{a, centerMixed()} {
		p := e.compile(t, CenterRegroup)
		c, err := startCenter(e.x, e.y, e.p, e.q, e.f, CenterLimits{})
		if err != nil {
			t.Fatal(err)
		}
		var weights [64]int
		for j := range weights {
			weights[j] = c.shift(uint64(1) << j)
		}
		if want := uint64(regroupExhaust(c.rows, c.cols, weights)) + uint64(len(e.y)); want != p.CutPrice() {
			t.Fatal(i, want, p.CutPrice())
		}
		baseline, global := e.compile(t, CenterCut).CutPrice(), e.compile(t, CenterBundle).CutPrice()
		if baseline != []uint64{15, 507}[i] || global != []uint64{15, 409}[i] {
			t.Fatal(i, baseline, global)
		}
		t.Log("baseline, global groups", baseline, global)
		if p.CutPrice() != []uint64{13, 409}[i] {
			t.Fatal(i, p.CutPrice(), p.Stats())
		}
		t.Log(i, p.CutPrice(), p.Stats(), p.Compiled())
	}
}

// All combinations of t bits. Each bit has three identical copies.
// A random shuffle permutes the point order, and the centers may be
// entirely unrelated. Try the most expensive old search only at small t.
func TestCenterTriples(t *testing.T) {
	rng := rand.New(rand.NewPCG(121, 275))
	for d := 1; d <= 7; d++ {
		n := 1 << d
		f := make([]int64, 65)
		for i := range f {
			f[i] = int64(5 + 7*i + i*i*i)
		}
		for trial := range 4 {
			order := rng.Perm(64)
			x := make([]uint64, n)
			for i := range n {
				for j := range d {
					if i>>j&1 != 0 {
						for k := range 3 {
							x[i] |= uint64(1) << order[j*3+k]
						}
					}
				}
			}
			a := centerExample{x, x, 0, 0, f}
			for _, method := range []CenterMethod{CenterBundle, CenterRegroup} {
				if got := a.compile(t, method).CutPrice(); got != uint64((d+1)*n) {
					t.Fatal(d, got)
				}
			}
			if d <= 4 {
				if trial != 0 {
					a.p, a.q = rng.Uint64(), rng.Uint64()
				}
				if got := a.compile(t, CenterCut).CutPrice(); got != uint64(2*n*n-n) {
					t.Fatal(d, got)
				}
				a.compile(t, CenterRegroup)
			}
		}
	}
}
