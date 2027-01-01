package digitwork

import (
	"sort"
	"testing"
)

// Center the low and middle digits exactly in this experiment. For every
// pairwise difference in the point set, clip b*a and b*c-a to [-K,K].
// The residues left by clipping have magnitude <= floor(b/2).
func centeredCarryLimit(k, b int) int {
	s := k + b/2
	p := s / b
	z := min(p, s-b*p)
	points := p*(p+1) + z + 1
	span := b*p + z
	images := 1 + span*(carryCapacity/k)
	limit := 0
	for images >= points {
		images /= points
		limit++
	}
	if k == 256 && b == 255 {
		// A 24-bit span has at most one spare value. All high
		// coefficients must vanish, overloading a residue modulo b.
		if 256*(carryCapacity/k)-255 >= (1<<24)-1 || ((4096+b-1)/b)*4096 <= 1+(1<<24)/b {
			panic("residue bound")
		}
		limit = min(limit, 11)
	}
	return limit
}

func centeredCarryBuild(k, b int) int {
	r := b / 2
	a := (k + r) / b
	c := (k + r + a) / b
	// Use |a|+1, not |c|+1. If the aggregate of the low carries
	// vanishes, all a_i=0 and then each |c_i|<=a.
	m := a + 1
	t := 1
	best := 0
	for g := 1; g <= 12; g++ {
		t *= m
		if t > 32768 {
			break
		}
		sum := (t - 1) / (m - 1)
		u := (c*sum + b - 1) / b
		if int64(u+1)*int64(sum)*int64(k) <= carryCapacity {
			best = g
		}
	}
	return best
}

func checkMixedCarry(t *testing.T, k, b, m, low, l int, ws []carryWeight) {
	t.Helper()
	if carryCheckWeights(t, k, b, m, b/2+4, ws) != l {
		t.Fatal(k, l)
	}
	var weights []int
	for _, w := range ws {
		p, q := w.pair(b)
		weights = append(weights, energyAbs(p), energyAbs(q))
	}
	for range low {
		// The single odd coefficient can be eliminated modulo m.
		// All remaining terms must be multiples of m.
		odd := -1
		for j, v := range weights {
			if v%2 == 1 && odd < 0 {
				odd = j
			} else if v%m != 0 {
				t.Fatal(k, weights)
			}
		}
		if odd < 0 {
			t.Fatal(k, weights)
		}
		weights = append(weights[:odd], weights[odd+1:]...)
		for j := range weights {
			weights[j] /= m
		}
	}
	sort.Ints(weights)
	sum := 0
	for _, v := range weights {
		if v <= (m-1)*sum {
			t.Fatal(k, v, sum)
		}
		sum += v
	}
	t.Log(k, "remaining weights", weights)
}

func TestCarryMixed(t *testing.T) {
	checkMixedCarry(t, 928, 133, 8, 2, 18065, []carryWeight{{-128, 15808, 0}, {11, 1975, 19}, {31, 27, -1}, {1, 0, -64}})
	checkMixedCarry(t, 1540, 103, 16, 2, 10890, []carryWeight{{-537, 10225, -9}, {1, 40, 24}, {-2, 2, -50}})
}

// The constrained carry set at b=223 permits seven points in a
// witness set even though a 3-by-3 square is too large.
func TestCarryBoundary335(t *testing.T) {
	const b = 223
	var ws []carryWeight
	spread := 0
	for i := range 8 {
		w := carryWeight{0, -1, -220}
		mult := 1
		if i < 3 {
			for range i {
				mult *= 7
			}
		} else {
			w = carryWeight{2, -6, 0}
			for range i - 3 {
				mult *= 8
			}
		}
		w = carryWeight{mult * w.x, mult * w.y, mult * w.z}
		ws = append(ws, w)
		p, q := w.pair(b)
		largest := 0
		for a := -2; a <= 2; a++ {
			for c := -2; c <= 2; c++ {
				if a == 0 && c == 0 || energyAbs(b*c-a) > 446 {
					continue
				}
				v := energyAbs(p*a + q*c)
				if v <= spread {
					t.Fatal(i, a, c, v, spread)
				}
				largest = max(largest, v)
			}
		}
		spread += largest
	}
	if carryCheckWeights(t, 335, b, 3, b/2, ws) != 50045 {
		t.Fatal(ws)
	}
}

func TestCarryCenteredRange(t *testing.T) {
	// The last six exclusions use TestCarryFrontierFull. Run that
	// opt-in test to replay the finite enumeration as well.
	type band struct{ first, last, construct, bound int }
	want := []band{
		{133, 254, 12, 12}, {255, 255, 11, 12}, {256, 334, 11, 11}, {335, 335, 8, 8},
		{336, 467, 7, 7}, {468, 527, 6, 6}, {528, 532, 5, 6}, {533, 693, 5, 5},
		{694, 928, 4, 4}, {929, 937, 3, 4}, {938, 1540, 3, 3}, {1541, 1553, 2, 3}, {1554, 2047, 2, 2},
	}
	good, cases := 0, 0
	for _, row := range want {
		for k := row.first; k <= row.last; k++ {
			if k != 133+cases {
				t.Fatal(k, cases)
			}
			cases++
			top, old := fixedCarryLimit(k)
			_, built := fixedCarryMethods(k, top)
			bound := 0
			for b := 65; b <= top; b += 2 {
				bound = max(bound, centeredCarryLimit(k, b))
			}
			built = max(built, centeredCarryBuild(k, top))
			// The witnesses are independently checked in TestCarryAssignDigits,
			// TestCarryMixed and TestCarryBoundary335, including float budgets.
			switch {
			case k >= 241 && k <= 254:
				built = max(built, 12)
			case k == 335:
				built = max(built, 8)
			case k >= 521 && k <= 527:
				built = max(built, 6)
			case k >= 921 && k <= 928:
				built = max(built, 4)
			case k >= 1527 && k <= 1540:
				built = max(built, 3)
			case k >= 1554 && k <= 1559:
				bound = min(bound, 2)
			}
			if built != row.construct || bound != row.bound || bound > old || built > bound {
				t.Fatal(k, top, built, bound, old, row)
			}
			if built == bound {
				good++
			}
		}
		t.Log(row)
	}
	if cases != 1915 || good != 1887 {
		t.Fatal(cases, good)
	}
}
