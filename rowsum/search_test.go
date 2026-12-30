package rowsum

import (
	"math/rand/v2"
	"testing"
)

func TestExtraSearch(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261229, 855))
	var sweepN, pairN, factorN, coverN, improved, closed int
	for trial := 0; trial < 1200; trial++ {
		m, k := 6+rng.IntN(14), 6+rng.IntN(13)
		a := make([]int8, m*k)
		for i := range a {
			if rng.IntN(5) >= trial%4 {
				a[i] = 1
			}
			if trial%7 == 2 {
				a[i] = int8(rng.IntN(4) - 1)
			}
		}
		old := Options{}
		if trial%3 == 1 {
			old.WedgeBudget = -1
		}
		_, before, err := Compile(a, m, k, old)
		if err != nil {
			t.Fatal(err)
		}
		opt := old
		if trial%5 != 1 {
			opt.OverlapBudget = int64(rng.IntN(2048))
		}
		if trial%5 != 2 {
			opt.FactorBudget = int64(rng.IntN(50000))
		}
		if trial%5 != 3 {
			opt.ConflictBudget = int64(rng.IntN(20000))
		}
		if trial%5 != 4 {
			opt.ExtraBudget = int64(rng.IntN(2000))
		}
		after := product(t, a, m, k, opt, rng)
		if after.Additions > before.Additions || after.LowerBound < before.LowerBound ||
			after.OverlapWedges > opt.OverlapBudget || after.FactorWork > opt.FactorBudget ||
			after.ConflictWork > opt.ConflictBudget || after.ExtraWork > opt.ExtraBudget {
			t.Fatal(trial, a, before, after, opt)
		}

		sweepN += after.OverlapCores
		pairN += after.PairCores
		factorN += after.Factored
		coverN += after.ConflictCores
		if after.Additions < before.Additions {
			improved++
		}
		if after.Optimal() && !before.Optimal() {
			closed++
		}
	}
	if min(sweepN, pairN, factorN, coverN, improved, closed) == 0 {
		t.Fatal("untested path", sweepN, pairN, factorN, coverN, improved, closed)
	}
	t.Log("sweeps", sweepN, "pairs", pairN, "factored", factorN, "covers", coverN, "improved", improved, "closed", closed)
}
