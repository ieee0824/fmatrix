// Command trainbound verifies local prices and their five-column separation.
// It uses direct row restrictions and all ordered trees. It imports no planner.
package main

import (
	"fmt"
	"math/rand"
)

func check(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}

func bit(ok bool) int {
	if ok {
		return 1
	}
	return 0
}

// A key is an interval of actual int64 coefficients. When signs are
// identified, the first non-self-negative coefficient fixes the orientation.
func key(a []int64, signed bool) string {
	if signed {
		for _, c := range a {
			if c == -c {
				continue
			}
			if c < 0 {
				b := make([]int64, len(a))
				for j, v := range a {
					b[j] = -v
				}
				a = b
			}
			break
		}
	}
	return fmt.Sprint(a)
}

func part(a, x []int64, l, r int) (bool, int64) {
	var v int64
	present := false
	for j := l; j < r; j++ {
		present = present || a[j] != 0
		v += a[j] * x[j]
	}
	return present, v
}

type price struct {
	trueCost, fiveProxy, lower, upper int
}

func (p price) add(q price) price {
	return price{p.trueCost + q.trueCost, p.fiveProxy + q.fiveProxy,
		p.lower + q.lower, p.upper + q.upper}
}

// Count the three equalities on structural pairs. Separately, count raw
// visits and subtract the two kinds of contracted one-child nodes.
func split(a, xs [][]int64, l, t, r int, signed bool) price {
	seen := make(map[string]bool)
	var n, zl, zr, zp, z00 int
	var u, d2, al, ar, c, jl, jr, z int
	for _, row := range a {
		k := key(row[l:r], signed)
		if seen[k] {
			continue
		}
		seen[k] = true
		for _, x := range xs {
			left, v := part(row, x, l, t)
			right, w := part(row, x, t, r)
			al += bit(v != 0)
			ar += bit(w != 0)
			c += bit(v+w != 0)
			jl += bit(v != 0 && !right)
			jr += bit(w != 0 && !left)
			z += bit(v != 0 && v+w == 0)
			if !left || !right {
				continue
			}
			n++
			u += bit(v != 0) + bit(w != 0)
			d2 += bit(v != 0 && w != 0)
			zl += bit(v == 0)
			zr += bit(w == 0)
			zp += bit(v+w == 0)
			z00 += bit(v == 0 && w == 0)
		}
	}
	cost := u + d2
	proxy := 9*u - 3*(n-zp)
	check(cost == 3*n-2*(zl+zr)+z00, "structural pair price")
	check(proxy == 15*n-9*(zl+zr)+3*zp, "structural proxy")
	check(cost == 2*(al+ar)-c-z-jl-jr, "raw price")
	check(proxy == 9*(al+ar)-3*c-6*(jl+jr), "raw proxy")
	al, ar, c = al-jl, ar-jr, c-jl-jr
	check(u == al+ar && c == n-zp, "one-child adjustment")
	lo := max(0, al-c, ar-c)
	hi := min(al, ar, n-c, (u-c)/2)
	lower, upper := 2*u-c-hi, 2*u-c-lo
	check(lower <= cost && cost <= upper && 5*upper <= proxy &&
		proxy <= 6*cost, "local interval")
	return price{cost, proxy, lower, upper}
}

// Enumerate all ordered full binary trees. Each price is a sum on one
// complete tree, never an independently minimized pair of subproblems.
func trees(a, xs [][]int64, signed bool) []price {
	type interval struct{ l, r int }
	memo := make(map[interval][]price)
	var visit func(int, int) []price
	visit = func(l, r int) []price {
		if r-l == 1 {
			return []price{{}}
		}
		if found, ok := memo[interval{l, r}]; ok {
			return found
		}
		var out []price
		for t := l + 1; t < r; t++ {
			root := split(a, xs, l, t, r, signed)
			left, right := visit(l, t), visit(t, r)
			for _, p := range left {
				for _, q := range right {
					out = append(out, root.add(p).add(q))
				}
			}
		}
		memo[interval{l, r}] = out
		return out
	}
	return visit(0, len(a[0]))
}

func small() {
	// Same marginals (al,ar,c)=(2,2,2), different true costs.
	a := [][]int64{{1, 1}}
	p := split(a, [][]int64{{1, 0}, {0, 1}, {1, -1}}, 0, 1, 2, true)
	q := split(a, [][]int64{{0, 0}, {1, 1}, {1, 1}}, 0, 1, 2, true)
	check(p == (price{5, 30, 5, 6}) && q == (price{6, 30, 5, 6}), "marginals")
	// Triples of training columns, zero inputs, opposite rows and
	// coefficients that are their own negatives modulo 2^64.
	rng := rand.New(rand.NewSource(317))
	alphabet := []int64{0, 0, 1, -1, 2, -2, -1 << 63}
	vectors := func(n, d int) [][]int64 {
		rows := make([][]int64, n)
		for i := range rows {
			rows[i] = make([]int64, d)
			for j := range rows[i] {
				rows[i][j] = alphabet[rng.Intn(len(alphabet))]
			}
		}
		return rows
	}
	for rep := 0; rep < 256; rep++ {
		d := 2 + rep%6
		rows, xs := vectors(2+rng.Intn(7), d), vectors(3, d)
		for j, c := range rows[0] {
			rows[1][j] = -c
		}
		for _, signed := range []bool{false, true} {
			all := trees(rows, xs, signed)
			best, first := all[0].trueCost, all[0].fiveProxy
			for _, v := range all {
				best = min(best, v.trueCost)
				first = min(first, v.fiveProxy)
			}
			for _, v := range all {
				check(v.fiveProxy != first || 5*v.trueCost <= 6*best, "tree ratio")
			}
		}
	}
}

func witness(k int) {
	w, m := 3*k/5-1, k*k
	a := make([][]int64, 0, m)
	for i := 1; i <= k; i++ {
		for j := 1; j <= k; j++ {
			a = append(a, []int64{int64(100*k + j%w), int64(i + 1), int64(-i),
				int64(3*k + j), -int64(3*k + j + 1)})
		}
	}
	all := trees(a, [][]int64{{1, 1, 1, 1, 1}}, true)
	check(len(all) == 14, "tree count")
	exact, approx := all[0], all[0]
	for _, v := range all {
		if v.trueCost < exact.trueCost {
			exact = v
		}
		if v.fiveProxy < approx.fiveProxy {
			approx = v
		}
	}
	var exactCount, proxyCount int
	for _, v := range all {
		exactCount += bit(v.trueCost == exact.trueCost)
		proxyCount += bit(v.fiveProxy == approx.fiveProxy)
	}
	check(exactCount == 1 && proxyCount == 1, "strict minimizers")
	check(exact.trueCost == 6*k+4*m && exact.fiveProxy == 30*k+24*m, "best tree")
	check(approx.trueCost == 6*k+3*w*k+3*m && approx.fiveProxy == 5*approx.trueCost, "proxy tree")
	check(exact.upper == exact.trueCost, "tightened price")
	fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%.8f\n", k, m, len(all), exact.trueCost,
		approx.trueCost, exact.fiveProxy, approx.fiveProxy,
		float64(approx.trueCost)/float64(exact.trueCost))
}

func main() {
	small()
	fmt.Println("k,rows,trees,opt,at_proxy,proxy5_at_opt,proxy5_min,ratio")
	for _, k := range []int{10, 20, 40, 80} {
		witness(k)
	}
}
