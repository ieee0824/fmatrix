package main

import "fmt"

// Each column stands for a cut v of one fixed source tree. Each row is
// the payoff against one allowed physical comparison tree.
type row [maxActive - 1]int64

// x/sum(x) is a distribution on source cuts. y/sum(y) is a distribution
// on comparison trees. Both attain bound/sum(x) in the finite game.
type proof struct {
	x     row
	y     []int64
	bound int64
}

// Solve max sum(y) subject to A^T y <= 1 and y >= 0. Its dual has
// min sum(x), Ax >= 1, x >= 0. The game value is the reciprocal.
// A is generated only by payoffs below. The verification of both
// witnesses is independent of the pivot sequence.
//
// We store a simplex dictionary with a common positive determinant.
// The table is transposed. Column j, before scaling, represents
// basic[j] + sum_i a[i,j]*free[i] = rhs[j].
// The objective has the same convention. Bland's rule handles ties.
//
// Integer bound specific to at most nine physical leaves. After expanding
// unit slack columns, every basis or bordered determinant is a minor of
// [A,-1] with an optional RHS row [1,...,1,0]. Its order is at
// most nine. In column v, entries are bounded by the number of cuts in
// the source subtree rooted at v. The product of these sizes is at most
// n! for n cuts, by induction using n*i!*(n-1-i)! <= n!. The RHS is
// bounded by one. Hadamard gives 3^9 * 8! = 793618560 < 2^30.
// Thus each numerator and denominator fits, and even a difference of
// two products is below 2^61. Do not raise maxActive without a new bound.
func solve(A []row, n int) proof {
	m := len(A)
	if n < 1 || n >= maxActive || m < 1 || m > 1430 {
		panic("physical game outside enumeration limits")
	}
	out := proof{y: make([]int64, m)}
	// The source tree itself is an allowed comparison in the unrestricted
	// case. Every entry is at least one because each cut occurs in W.
	for i, v := range A {
		allOne := true
		for _, x := range v[:n] {
			if x != 1 {
				allOne = false
				break
			}
		}
		if allOne {
			out.x[0], out.y[i], out.bound = 1, 1, 1
			return out
		}
	}
	tab := make([][maxActive]int64, m+1)
	basic := make([]int, n)
	free := make([]int, m)
	for i, v := range A {
		free[i] = i
		copy(tab[i][:n], v[:n])
		tab[i][n] = -1
	}
	for j := range n {
		basic[j] = m + j
		tab[m][j] = 1
	}
	det := int64(1)
	for {
		enter := -1
		for i := range m {
			if tab[i][n] < 0 && (enter < 0 || free[i] < free[enter]) {
				enter = i
			}
		}
		if enter < 0 {
			break
		}
		leave := -1
		for j := range n {
			a := tab[enter][j]
			if a <= 0 {
				continue
			}
			if leave < 0 {
				leave = j
				continue
			}
			lhs, rhs := tab[m][j]*tab[enter][leave], tab[m][leave]*a
			if lhs < rhs || lhs == rhs && basic[j] < basic[leave] {
				leave = j
			}
		}
		if leave < 0 {
			panic("unbounded positive payoff game")
		}
		pivot := tab[enter][leave]
		for i := range tab {
			if i == enter {
				continue
			}
			factor := tab[i][leave]
			if factor == 0 && pivot == det {
				continue
			}
			for j := 0; j <= n; j++ {
				if j == leave {
					continue
				}
				v := tab[i][j]*pivot - factor*tab[enter][j]
				if v%det != 0 {
					panic("nonintegral pivot")
				}
				v /= det
				if v <= -(1<<30) || v >= 1<<30 {
					panic("physical minor exceeded determinant bound")
				}
				tab[i][j] = v
			}
		}
		for j := 0; j <= n; j++ {
			if j != leave {
				tab[enter][j] = -tab[enter][j]
			}
		}
		tab[enter][leave], det = det, pivot
		basic[leave], free[enter] = free[enter], basic[leave]
	}
	out.bound = det
	for j, label := range basic {
		if label < m {
			out.y[label] = tab[m][j]
		}
	}
	for i, label := range free {
		if label >= m {
			out.x[label-m] = tab[i][n]
		}
	}
	return out
}

// verify checks optimality directly on every original payoff, even for
// zero-probability rows and columns. It returns the common strategy mass.
func verify(A []row, n int, p proof) (int64, error) {
	if n < 1 || n >= maxActive || len(A) == 0 || len(A) > 1430 ||
		len(A) != len(p.y) || p.bound <= 0 || p.bound >= 1<<30 {
		return 0, fmt.Errorf("invalid dimensions or certificate bound")
	}
	var sx, sy int64
	for i, v := range p.x {
		if v < 0 || v >= 1<<30 || i >= n && v != 0 {
			return 0, fmt.Errorf("invalid source weight at cut %d", i+1)
		}
		sx += v
	}
	var primal row
	for i, a := range A {
		y := p.y[i]
		if y < 0 || y >= 1<<30 {
			return 0, fmt.Errorf("invalid comparison weight at tree %d", i)
		}
		sy += y
		var dual int64
		for j, coeff := range a[:n] {
			if coeff < 1 || coeff > int64(n) {
				return 0, fmt.Errorf("invalid payoff at tree %d cut %d", i, j+1)
			}
			dual += coeff * p.x[j]
			primal[j] += coeff * y
		}
		if dual < p.bound {
			return 0, fmt.Errorf("dual inequality at tree %d: %d < %d", i, dual, p.bound)
		}
	}
	if sx == 0 || sx != sy {
		return 0, fmt.Errorf("unmatched masses %d and %d", sx, sy)
	}
	for j, v := range primal[:n] {
		if v > p.bound {
			return 0, fmt.Errorf("primal inequality at cut %d: %d > %d", j+1, v, p.bound)
		}
	}
	return sx, nil
}
