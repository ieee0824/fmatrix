package main

import (
	"fmt"
	"math/big"
)

// For nonnegative integer weights adding to s, equalizing any pair
// maximizes the product of the corresponding affine factors.
func maxBox(s *big.Int, m int, scale, offset *big.Int) *big.Int {
	if m <= 0 || s.Sign() < 0 || scale.Sign() <= 0 || offset.Sign() < 0 {
		panic("invalid box")
	}
	a, r := new(big.Int).QuoRem(s, num(m), new(big.Int))
	small := lplus(ltimes(a, scale), offset)
	extra := int(r.Int64())
	return ltimes(power(small, m-extra), power(lplus(small, scale), extra))
}

// Sum of m row budgets required for an affine product >= target.
func totalBudget(target *big.Int, m int, scale, offset *big.Int) *big.Int {
	lo, hi := num(0), num(1)
	for maxBox(hi, m, scale, offset).Cmp(target) < 0 {
		hi.Lsh(hi, 1)
	}
	for lminus(hi, lo).Cmp(num(1)) > 0 {
		x := new(big.Int).Rsh(lplus(hi, lo), 1)
		if maxBox(x, m, scale, offset).Cmp(target) >= 0 {
			hi = x
		} else {
			lo = x
		}
	}
	return hi
}

func hasDistinctTop(k, m int, total, count *big.Int) bool {
	if k < 1 || m < 2 {
		panic("top dimensions")
	}
	J := maxBox(total, m, num(2*k), num(1))
	if J.Cmp(count) < 0 {
		return true
	}
	// Do not divide by the norm of a possible zero row.
	if maxBox(total, m-1, num(2*k), num(1)).Cmp(count) >= 0 {
		return false
	}
	// rho >= 2/3, and 2rho-1 > covariance bound.
	return ltimes(num(7*k-2), count).Cmp(ltimes(num(6*k), J)) >= 0 &&
		ltimes(num(8*k-1), count).Cmp(ltimes(num(7*k), J)) > 0
}

type peelBounds struct {
	counting, density, combined *big.Int
	layers                      int
}

func peel(k, n, m int) peelBounds {
	if k < 1 || k > 1<<20 || n <= m || m < 2 || m > 16 || n > 64 {
		panic("coefficient bounds")
	}
	Q := num(2*k + 1)
	count, volume := power(Q, n), power(Q, n-m)
	counting := totalBudget(count, m, num(2*k), num(1))
	var density *big.Int
	for r := 1; r <= m; r++ {
		// r is the number of independent, active rows after
		// eliminating coordinates which vanish in every relation.
		s := lplus(num(r), totalBudget(volume, r, num(1), num(0)))
		if density == nil || s.Cmp(density) < 0 {
			density = s
		}
	}
	out := peelBounds{counting, density, counting, 0}
	if out.combined.Cmp(density) < 0 {
		out.combined = density
	}
	if n > 2*m {
		low := peel(k, n-m, m)
		candidate := lplus(totalBudget(volume, m, num(1), num(0)), low.combined)
		if candidate.Cmp(out.combined) > 0 && hasDistinctTop(k, m, lminus(candidate, num(1)), count) {
			out.combined = candidate
			out.layers = low.layers + 1
		}
	}
	return out
}

func maxFromSum(sum *big.Int, m int) *big.Int {
	return new(big.Int).Quo(lplus(sum, num(m-1)), num(m))
}

var peelGrid = [][2]int{{3, 2}, {5, 2}, {7, 2}, {7, 3}, {8, 3}, {9, 4}, {10, 4}, {11, 4}, {11, 5}, {12, 5}, {13, 5}, {14, 5}, {16, 6}, {19, 8}}
var peelLengths = []int{3, 4, 8, 13, 330, 331, 332, 511, 512, 768, 1024, 1152, 1536, 2048, 4096}

func showPeel() {
	fmt.Println("k,columns,observations,counting,sum_from_density,layers,sum_lower,price_lower,improvement")
	for _, k := range peelLengths {
		for _, v := range peelGrid {
			n, m := v[0], v[1]
			z := peel(k, n, m)
			a, b := maxFromSum(z.counting, m), maxFromSum(z.combined, m)
			fmt.Printf("%d,%d,%d,%s,%s,%d,%s,%s,%s\n", k, n, m, a, z.density, z.layers, z.combined, b, lminus(b, a))
		}
	}
}
