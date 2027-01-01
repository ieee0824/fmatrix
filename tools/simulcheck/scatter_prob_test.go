package main

import (
	"math"
	"math/big"
	"testing"
)

// All masses are unconditional. The radices are examined in order,
// never as independent trials. The last two moments are weighted by the
// probability of a direct assignment, and exclude the fallback.
type placementMass struct {
	first, remaining, already, swaps, extra float64
}

func placementDistribution(m, k int, levels []digitLimits) placementMass {
	if m < 3 || m%3 != 0 || k < 0 || len(levels) == 0 {
		panic("placement intervals")
	}
	r := m / 3
	var mass placementMass
	for index, d := range levels {
		ceiling := d.high
		if index > 0 {
			prev := levels[index-1]
			if d.low > prev.low || d.high < prev.high {
				panic("unsorted levels")
			}
			ceiling = prev.high
		}
		var counts [3]big.Int // low, high-only at or below the prior ceiling, above that ceiling
		var den, term big.Int
		for j := 0; j <= k; j++ {
			term.Binomial(int64(k), int64(j))
			term.Lsh(&term, uint(j))
			den.Add(&den, &term)
			i := 0
			if j > d.high {
				continue
			}
			if j > d.low {
				i = 1
			}
			if j > ceiling {
				i = 2
			}
			counts[i].Add(&counts[i], &term)
		}
		fraction := func(i int) float64 { v, _ := new(big.Rat).SetFrac(&counts[i], &den).Float64(); return v }
		p, q, s := fraction(0), fraction(1), fraction(2)
		// all[j] fits this radix with j top-only rows. high[j] also
		// has a row past the prior ceiling. No subtractive cancellation.
		all, high := make([]float64, r+1), make([]float64, r+1)
		all[0] = 1
		for i := range m {
			for j := min(r, i+1); j >= 1; j-- {
				high[j] = high[j]*p + high[j-1]*q + all[j-1]*s
				all[j] = all[j]*p + all[j-1]*(q+s)
			}
			all[0] *= p
		}
		onTop := 1.0
		for j, a := range all {
			if index == 0 {
				mass.first += a
			} else {
				a = high[j]
				mass.remaining += a
			}
			if j > 0 {
				onTop *= float64(r-j+1) / float64(m-j+1)
			}
			mass.already += a * onTop
			mass.swaps += a * float64(2*j) / 3
			// Expected number of top-only rows beyond the first in
			// each group. A group has three pairs and one triple.
			pair := float64(j*(j-1)) / float64(m*(m-1))
			triple := pair * float64(j-2) / float64(m-2)
			mass.extra += a * float64(r) * (3*pair - triple)
		}
	}
	return mass
}

func TestPlacementMass(t *testing.T) {
	for _, k := range []int{160, 176, 192, 208, 216, 220, 224, 228, 232, 240} {
		a := placementDistribution(384, k, wideTriples[:])
		direct := a.first + a.remaining
		if direct > 1+1e-12 || direct <= 0 || a.already > direct+1e-12 || a.extra < 0 || a.extra > a.swaps+1e-12 || a.swaps > direct*128+1e-12 {
			t.Fatal(k, a)
		}
		if k <= 160 && (a.already != 1 || a.swaps != 0) {
			t.Fatal(k, a)
		}
		b := placementDistribution(384, k, tripleLevels[:])
		full := b.first + b.remaining
		if full > 1+1e-12 || full+1e-12 < direct || b.first != a.first || b.already+1e-12 < a.already {
			t.Fatal(k, a, b)
		}
		if k == 224 && (math.Abs(direct-.957238537) > 1e-8 || math.Abs(full-.9925526) > 1e-7) {
			t.Fatal(k, a, b)
		}
		if k == 228 && (math.Abs(direct-.086418495) > 1e-8 || math.Abs(full-.3684218) > 1e-7) {
			t.Fatal(k, a, b)
		}
		t.Logf("K=%d full=%.9g noSwap=%.9g swapsIfDirect=%.9g extraIfDirect=%.9g", k, full, b.already, b.swaps/full, b.extra/full)
		t.Logf("K=%d b322=%.9g b310=%.9g direct=%.9g noSwap=%.9g swapsIfDirect=%.9g extraIfDirect=%.9g", k, a.first, a.remaining, direct, a.already, a.swaps/direct, a.extra/direct)
	}
}

// Compare the formula to every 6x3 support pattern weighted by the
// actual number of sign assignments. Covers both routes and failure.
func TestPlacementEnumeration(t *testing.T) {
	const m, k = 6, 3
	first, second := digitLimits{0, 1, 2}, digitLimits{0, 0, 3}
	var seen placementMass
	w := make([]int, m)
	for pattern := 0; pattern < 1<<(m*k); pattern++ {
		v := 1
		for i := range m {
			row := 0
			for j := range k {
				row += pattern >> (i*k + j) & 1
			}
			w[i] = row
			v <<= row
		}
		for i, d := range []digitLimits{first, second} {
			ok, p, s := true, 0, 0
			for j, c := range w {
				if c > d.high {
					ok = false
				}
				if j < 4 && c > d.low {
					p++
				}
			}
			if !ok {
				continue
			}
			groups, ok := anchoredRows(w, d.low)
			if !ok {
				continue
			}
			for j, g := range groups {
				for digit, row := range g {
					if row != j+digit*2 {
						s++
					}
				}
			}
			if i == 0 {
				seen.first += float64(v)
			} else {
				seen.remaining += float64(v)
			}
			if p == 0 {
				seen.already += float64(v)
			}
			seen.swaps += float64(p * v)
			seen.extra += float64((s - 2*p) * v)
			break
		}
	}
	got := placementDistribution(m, k, []digitLimits{first, second})
	norm := math.Pow(3, m*k)
	for _, pair := range [][2]float64{{got.first, seen.first}, {got.remaining, seen.remaining}, {got.already, seen.already}, {got.swaps, seen.swaps}, {got.extra, seen.extra}} {
		if math.Abs(pair[0]-pair[1]/norm) > 1e-13 {
			t.Fatal(got, seen, pair)
		}
	}
}
