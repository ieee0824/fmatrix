package main

import (
	"sort"
	"testing"
)

// Enumerate every integer vector of l1 norm <= t up to overall sign.
// Repetitions of the same index with the same sign are significant.
// Opposite signs on one coordinate are already represented after cancellation.
func sidonVerify(t *testing.T, c sidonCode) int {
	t.Helper()
	var w []int
	var l1 int
	var l2 int64
	for i := range c.count {
		u := c.weights[i]
		w = append(w, sidonB*u[0]-u[1], sidonC*u[1]-u[2])
		for _, x := range u {
			l1 += sidonAbs(x)
			l2 += int64(x) * int64(x)
		}
	}
	for _, x := range w {
		if x&1 == 0 {
			t.Fatal("even", x)
		}
	}
	if l1 >= 1<<24 {
		t.Fatal("inexact right", l1)
	}
	var a []int
	var walk func(int, int, int, int)
	walk = func(index, prevSign, left, sum int) {
		a = append(a, sidonAbs(sum))
		if left == 0 {
			return
		}
		for i := index; i < len(w); i++ {
			if i != index || prevSign >= 0 {
				walk(i, 1, left-1, sum+w[i])
			}
			if prevSign != 0 && (i != index || prevSign < 0) {
				walk(i, -1, left-1, sum-w[i])
			}
		}
	}
	walk(0, 0, c.distance/2-1, 0)
	sort.Ints(a)
	for i := 1; i < len(a); i++ {
		if a[i] == a[i-1] {
			t.Fatal("collision", c.count, i, a[i])
		}
	}
	t.Log("triples", c.count, "distance at least", c.distance, "signed sums", len(a), "l1", l1, "squared norm", l2)
	return len(a)
}

func TestSidonDistance(t *testing.T) {
	if sidonVerify(t, sidonWeights()) != 7833 || sidonVerify(t, cubicWeights()) != 562685 {
		t.Fatal("missing sums")
	}
}

func TestSidonEndpoints(t *testing.T) {
	for _, d := range []int{6, 8} {
		for n := 0; n <= 1152; n++ {
			for _, L := range []int{0, 1, 683, 957, 1024, 1490, 8192, 9216} {
				r := sidonRadius(d, n, L)
				p := 407 - r
				if r < -1 || r >= 407 || r >= 0 && d*p*p <= n*L || d*(p-1)*(p-1) > n*L {
					t.Fatal(d, n, L, r)
				}
			}
		}
	}
	for z := -(1 << 24) + 1; z < 1<<24; z += 127 {
		x, w, y := sidonSplit(z)
		if x+sidonB*(w+sidonC*y) != z || sidonAbs(x) > 204 || sidonAbs(w) > 204 {
			t.Fatal(z, x, w, y)
		}
	}
}
