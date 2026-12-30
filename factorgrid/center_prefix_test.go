package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// Enumerate reachable states at a cut without using the streaming code.
func prefixCounts(x, y []uint64, k int) map[uint64]int {
	prefix := uint64(1)<<k - 1
	out := make(map[uint64]int)
	for _, r := range x {
		a := r & prefix
		if _, ok := out[a]; ok {
			continue
		}
		states := make(map[[2]uint64]bool)
		for _, s := range y {
			states[[2]uint64{s &^ prefix, uint64(bits.OnesCount64(s & a))}] = true
		}
		out[a] = len(states)
	}
	return out
}

func TestCenterPrefix(t *testing.T) {
	for _, e := range centerSamples(384) {
		e.compile(t, CenterPrefix)
	}
	e := centerMixed()
	for range 2 {
		e.x, e.y = e.y, e.x
		e.p, e.q = e.q, e.p
		e.compile(t, CenterPrefix)
		e.compile(t, CenterHistogram)
	}
}

func TestCenterPrefixPrice(t *testing.T) {
	rng := rand.New(rand.NewPCG(56, 721))
	for trial := range 120 {
		k := 2 + rng.IntN(6)
		side := func() []uint64 {
			ids := rng.Perm(1 << k)[:1+rng.IntN(min(16, 1<<k))]
			var z []uint64
			for _, x := range ids {
				z = append(z, uint64(x))
			}
			return z
		}
		e := centerExample{side(), side(), rng.Uint64(), rng.Uint64(), centerProfile()}
		p := e.compile(t, CenterPrefix)
		states := make([]map[uint64]int, k+1)
		for i := range states {
			states[i] = prefixCounts(e.x, e.y, i)
		}
		var mul int
		for _, h := range states[k] {
			mul += h
		}
		cost := func(mask int) int {
			adds := mul - len(e.x)
			last := 0
			for i := 1; i <= k; i++ {
				if i < k && mask>>(i-1)&1 == 0 {
					continue
				}
				for a, h := range states[i] {
					adds += states[last][a&(uint64(1)<<last-1)] - h
				}
				last = i
			}
			return adds
		}
		got := p.Stats()
		if got.Multiplies != mul || got.Additions != cost(-1) {
			t.Fatal(got, mul, cost(-1))
		}
		for cuts := 0; cuts < 1<<(k-1); cuts++ {
			if cost(cuts) < got.Additions {
				t.Fatal("better coarsening", trial, cuts)
			}
		}
	}
}
