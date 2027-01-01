package main

import (
	"math/rand/v2"
	"testing"
)

func TestJoinedLayout(t *testing.T) {
	rng := rand.New(rand.NewPCG(601, 6010))
	samples := 0
	for _, k := range []int{512, 640, 768, 1024} {
		for _, short := range []bool{false, true} {
			v, d := joinChoice(k, short)
			maxDiff, norm, price := 0, 0, 0
			for i := range d.count {
				c := d.symbol(i, v.b)
				if c <= maxDiff {
					t.Fatal(k, short, "collision not excluded", i, c, maxDiff)
				}
				maxDiff += (v.m - 1) * c
				price += oddAbs(d.weight[i])
				norm += d.weight[i] * d.weight[i]
			}
			if !short {
				if v.m == 16 && [2]int{price, norm} != [2]int{102, 3598} {
					t.Fatal(v, d)
				}
				if v.m == 4 && [2]int{price, norm} != [2]int{255, 13107} {
					t.Fatal(v, d)
				}
			}
			for trial := range 10000 {
				var sum int
				var h [12]int
				for i := range d.count {
					h[i] = rng.IntN(v.m)
					if trial < v.m {
						h[i] = trial
					}
					sum += h[i] * d.symbol(i, v.b)
				}
				for i := d.count - 1; i >= 0; i-- {
					c := d.symbol(i, v.b)
					if sum/c != h[i] {
						t.Fatal(v, h, i, sum)
					}
					sum %= c
				}
				if sum != 0 {
					t.Fatal(k, short, h)
				}
				samples++
			}
		}
	}
	t.Log("greedy recoveries", samples)
}

// Full search in the one-column-per-group class. Enumerate the
// differences in a pair, then pass the possible carries to the next
// pair. Signs and order within a pair do not affect the difference set.
func TestJoinedSparseMinimum(t *testing.T) {
	const (
		m         = 16
		b         = 204
		maxPrice  = 102
		maxSquare = 3598
		limit     = 78
		radius    = (m - 1) * limit
		carries   = radius / b
	)
	type pair struct {
		i, j, l1, l2 int
		diff         [radius + 1]bool
		shift        [carries + 1]bool
	}
	var pairs []*pair
	for i := 1; i <= limit; i++ {
		for j := i + 1; i+j <= limit; j++ {
			p := &pair{i: i, j: j, l1: i + j, l2: i*i + j*j}
			ok := true
			for x := 1 - m; x < m; x++ {
				for y := 1 - m; y < m; y++ {
					z := oddAbs(i*x + j*y)
					if z == 0 && (x != 0 || y != 0) {
						ok = false
					}
					p.diff[z] = true
				}
			}
			if ok {
				for u := 0; u <= carries; u++ {
					p.shift[u] = p.diff[u*b]
				}
				pairs = append(pairs, p)
			}
		}
	}

	considered, solutions := 0, 0
	for _, a := range pairs {
		for _, mid := range pairs {
			p, n := a.l1+mid.l1, a.l2+mid.l2
			if p+17 > maxPrice && n+257 > maxSquare {
				continue
			}
			blocked := [carries + 1]bool{}
			for u, possible := range a.shift {
				if !possible {
					continue
				}
				if u > 0 && mid.diff[u] {
					blocked[0] = true
					break
				}
				for j := 1; j <= carries; j++ {
					// j*b+u <= 1025 <= radius.
					if mid.diff[j*b-u] || mid.diff[j*b+u] {
						blocked[j] = true
					}
				}
			}
			if blocked[0] {
				continue
			}
			for _, c := range pairs {
				if p+c.l1 > maxPrice && n+c.l2 > maxSquare {
					continue
				}
				considered++
				ok := true
				for j := 1; j <= carries; j++ {
					if blocked[j] && c.diff[j] {
						ok = false
						break
					}
				}
				if !ok {
					continue
				}
				solutions++
				got := [6]int{a.i, a.j, mid.i, mid.j, c.i, c.j}
				if got != [6]int{1, 16, 2, 32, 3, 48} {
					t.Fatal("additional solution", got)
				}
			}
		}
	}
	if len(pairs) != 1063 || considered != 3668607 || solutions != 1 {
		t.Fatal(len(pairs), considered, solutions)
	}
	t.Log("pairs", len(pairs), "after two pairs", considered, "solutions", solutions)
}
