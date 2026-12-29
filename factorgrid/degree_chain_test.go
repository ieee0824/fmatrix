package factorgrid

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

// Enumerate all cuts of a short support, constructing every actual
// schedule so the oracle does not share the transition price table.
func degreeSchedules(p *DegreePlan, arbitrary bool, visit func(*DegreePlan)) {
	var extend func(uint64, []uint64)
	extend = func(left uint64, groups []uint64) {
		if left == 0 {
			q, e := p.partition(groups)
			if e != nil {
				panic(e)
			}
			visit(q)
			return
		}
		first := left & -left
		rest := left ^ first
		for extra := rest; ; extra = (extra - 1) & rest {
			g := extra | first
			remaining := left ^ g
			if arbitrary || remaining == 0 || bits.TrailingZeros64(remaining) >= bits.Len64(g) {
				extend(remaining, append(groups, g))
			}
			if extra == 0 {
				break
			}
		}
	}
	extend(p.passes[0].mask, nil)
}

func verifyDegreeChoice(t *testing.T, p *DegreePlan, arbitrary bool, solve func(int) (*DegreePlan, error)) int {
	t.Helper()
	best := make(map[int]int)
	degreeSchedules(p, arbitrary, func(q *DegreePlan) {
		a, ok := best[q.WorkLen()]
		if !ok || a > q.Stats().Additions {
			best[q.WorkLen()] = q.Stats().Additions
		}
	})
	rows := 0
	for boundary := range best {
		for _, limit := range []int{boundary - 1, boundary} {
			want := maxBandInt
			for n, a := range best {
				if n <= limit {
					want = min(want, a)
				}
			}
			q, e := solve(limit)
			if want == maxBandInt {
				if e != ErrWork {
					t.Fatal(limit, p, e)
				}
			} else if e != nil || q.WorkLen() > limit || q.Stats().Additions != want {
				t.Fatal("choice", p.k, p.r, p.s, p.Passes(), limit, want, q, e)
			}
			rows++
		}
	}
	return rows
}

func TestConsecutive(t *testing.T) {
	rng := rand.New(rand.NewPCG(293, 71))
	n := 0
	for k := 2; k <= 16; k++ {
		for r := 1; r <= k/2; r++ {
			for s := 1; s <= k/2; s++ {
				d := min(r, s)
				for _, mask := range []uint64{(uint64(2) << d) - 1, 1 + rng.Uint64N((uint64(2)<<d)-1)} {
					p, err := CompileDegrees(k, r, s, degreeWeights(d, mask))
					if err != nil {
						t.Fatal(err)
					}
					n += verifyDegreeChoice(t, p, false, p.Consecutive)
				}
			}
		}
	}
	t.Log("thresholds", n)
}
