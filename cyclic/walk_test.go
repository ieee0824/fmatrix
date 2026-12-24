package cyclic

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestEveryWalk(t *testing.T) {
	count, split := 0, 0
	for m := uint32(2); m <= 24; m++ {
		// Short, sometimes one-point intervals interleaved with long
		// ones. Check every step, not only the optimizing one.
		var u, v []Run
		for i := uint32(1); i < m; i++ {
			if i%3 != 2 {
				u = append(u, Run{int32(i), int32(i) - 8})
			}
			if i%4 < 2 {
				v = append(v, Run{int32(i), int32(i*i) - 3})
			}
		}
		x, y := runSignal{period: m, last: 17}, runSignal{period: m, last: -19}
		value := func(c []Run, last int32, at uint32) int64 {
			for _, r := range c {
				if uint32(r.End) > at {
					return int64(r.Value)
				}
			}
			return int64(last)
		}
		for a := uint32(1); a < m; a++ {
			if gcd(a, m) != 1 {
				continue
			}
			for b := range m {
				var want int64
				for i := range m {
					want += 3 * value(u, x.last, i) * value(v, y.last, (a*i+b)%m)
				}
				z := runAxes{m, a, b, 3}
				for c := uint32(1); c < m; c++ {
					e := a * c % m
					for _, back := range []bool{false, true} {
						n := e
						if back {
							n = m - e
						}
						w := stride{left: c, right: n, backward: back}
						got := walkCycles(&x, &y, u, v, z, w)
						if got != want {
							t.Fatal(z, w, got, want)
						}
						count++
						if gcd(c, m) > 1 {
							split++
						}
					}
				}
			}
		}
	}
	t.Log(count, split)
}

func TestLongWalk(t *testing.T) {
	rng := rand.New(rand.NewPCG(6612, 501971))
	for _, m := range []int{math.MaxInt32, 1 << 30, 3 << 28, 65537} {
		for _, a := range []int32{1, -1, 3, 5, 11, 201721, 1134903170, int32(m/2 - 1)} {
			x, y := randomPattern(rng, m, 7), randomPattern(rng, m, 12)
			x.Step, y.Step = 1, a
			p := patternPlan(t, m, []Pattern{x}, []Pattern{y})
			var got, want [1]int64
			p.simpleRow(want[:], 0, byFloors)
			if err := p.MulWalk(got[:]); err != nil || got != want {
				t.Fatal(m, a, got, want, err)
			}
		}
	}
}
