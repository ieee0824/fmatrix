package main

import "testing"

// Independent of the price-interval program and the hierarchy planner.
// Indices are suffix and prefix capacities. Only the upper triangle is listed.
func nineMiddle(a, b int) int {
	if a > b {
		a, b = b, a
	}
	switch a {
	case 1:
		return 1
	case 2:
		return [...]int{2, 3, 4, 5, 6, 6, 7}[b-2]
	case 3:
		return [...]int{7, 10, 15, 20, 24}[b-3]
	case 4:
		return [...]int{22, 41, 68}[b-4]
	case 5:
		return 106
	}
	panic("invalid capacity")
}

type nineCell struct {
	leaves int
	excess int
}

func nineBase() ([10][10]nineCell, nineCell) {
	var g [10][10]nineCell
	var base nineCell
	for a := 0; a < 10; a++ {
		for b := 0; b < 10 && a+b <= 10; b++ {
			if a*b == 0 {
				g[a][b].leaves = 1
				continue
			}
			x, y, z := g[a-1][b], g[a][b-1], g[a-1][b-1]
			k := nineMiddle(a, b)
			g[a][b] = nineCell{
				x.leaves + y.leaves + k*z.leaves,
				x.excess + y.excess + k*z.excess + k*(k+1)*(k+5)/6,
			}
			if a+b == 10 {
				base.leaves += g[a][b].leaves
				base.excess += g[a][b].excess
			}
		}
	}
	return g, base
}

// step=1 starts at the reference arity, step=2 continues in the same
// direction. The linear charges increase strictly with step in both directions.
func nineDelta(z nineCell, k, sign, step int) nineCell {
	j := k + step
	if sign < 0 {
		j = k + 1 - step
	}
	return nineCell{sign * z.leaves, sign * (z.excess + j*(j+3)/2)}
}

func TestNineMillion(t *testing.T) {
	const d = 1_000_000
	const splits = 3_599_944
	g, base := nineBase()
	if base != (nineCell{998222, 2593869}) {
		t.Fatalf("base %v", base)
	}
	dn, dc := d-base.leaves, splits-(d-1)-base.excess
	// Include ties in the first inequality to test the degree lower bound.
	limit1 := 13*dc - 44*dn + 4*21
	// Exclude ties in the second inequality to disprove a cheaper tree.
	limit2 := 19*(dc-1) - 65*dn + 2*84
	if limit1 != 840 || limit2 != 23 || 19*dc-65*dn+2*84 != 42 {
		t.Fatal("charge limits")
	}
	cheap := []int{0}
	first, second := 0, 0
	for a := 1; a < 10; a++ {
		for b := 1; a+b <= 10; b++ {
			i, j := min(a, b), max(a, b)
			z, k := g[a-1][b-1], nineMiddle(a, b)
			for _, s := range []int{-1, 1} {
				x := nineDelta(z, k, s, 1)
				p := 13*x.excess - 44*x.leaves
				q := 19*x.excess - 65*x.leaves
				if s > 0 || k >= 2 {
					y := nineDelta(z, k, s, 2)
					if 13*y.excess-44*y.leaves <= 0 {
						t.Fatalf("second charge at (%d,%d), sign %d", a, b, s)
					}
					if p <= limit1 && 19*y.excess-65*y.leaves <= limit2 {
						t.Fatalf("cheap second step at (%d,%d), sign %d", a, b, s)
					}
				}
				if p < 0 {
					// Each state one level below the diagonal occurs twice.
					if i != 3 || j != 6 || p != -21 || s != -1 {
						t.Fatalf("first negative (%d,%d) %+v", a, b, x)
					}
					first++
				}
				if p > limit1 {
					continue
				}
				if i == 5 && j == 5 && s == -1 && (k != 106 || q != 4388) {
					t.Fatal("degree certificate")
				}
				switch {
				case q < 0:
					// Each diagonal state occurs once.
					if i != 3 || j != 7 || q != -84 || x != (nineCell{210, 714}) {
						t.Fatalf("second negative (%d,%d) %+v", a, b, x)
					}
					second++
				case q == 0:
					if x != (nineCell{38, 130}) {
						t.Fatalf("tie (%d,%d) %+v", a, b, x)
					}
				case q <= limit2:
					if 2*q <= limit2 {
						t.Fatalf("two cheap moves possible at (%d,%d)", a, b)
					}
					cheap = append(cheap, x.leaves)
				}
			}
		}
	}
	if first != 2 || second != 2 {
		t.Fatal("negative move multiplicities")
	}
	// Both -84 moves are mandatory. A surplus leaf costs 65, leaving
	// room for no trimming and at most one nonzero positive charge.
	for _, v := range cheap {
		if (dn-2*210-v)%38 == 0 {
			t.Fatalf("residue not excluded by %d", v)
		}
	}

	// Construct actual parent counts in descending capacity sum. Count
	// all split positions directly, independently of excess and charges.
	var count, change [10][10]int
	for a := 1; a < 10; a++ {
		count[a][10-a] = 1
	}
	change[3][7], change[7][3] = 1, 1
	change[3][4], change[2][6], change[1][1] = 36, -1, 1
	total, degree := 8, 2 // nine roots joined by eight binary nodes
	for level := 10; level >= 2; level-- {
		for a := 1; a < level; a++ {
			b := level - a
			y, u, k := count[a][b], change[a][b], nineMiddle(a, b)
			if u < -y || u > y {
				t.Fatalf("too few parents at (%d,%d)", a, b)
			}
			count[a-1][b] += y
			count[a][b-1] += y
			count[a-1][b-1] += y*k + u
			num, sign := u, 1
			if u < 0 {
				num, sign = -u, -1
			}
			for i, copies := range [...]int{y - num, num} {
				if copies > 0 {
					r := k + 2 + sign*i
					total += copies * ((r - 1) * r * (r + 1) / 6)
					degree = max(degree, r)
				}
			}
		}
	}
	if count[3][4] != 264 || count[2][6] != 29 || count[1][1] != 212993 {
		t.Fatal("unexpected parent counts")
	}
	leaves := count[0][0]
	for i := 1; i < 10; i++ {
		leaves += count[i][0] + count[0][i]
	}
	if leaves != d || total != splits || degree != 108 {
		t.Fatalf("leaves=%d splits=%d degree=%d", leaves, total, degree)
	}
	t.Logf("leaves=%d cover_limit=9 splits=%d degree=%d", leaves, total, degree)
}
