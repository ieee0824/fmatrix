package main

import (
	"fmt"
	"math/bits"
	"math/rand/v2"
)

// Evaluate the inequalities literally, without flags or local DP.
// The first endpoint receives award[i] and the second its complement.
func brute(nodes []vertex, edges []link) (bool, bool) {
	award := make([]int, len(edges))
	b := make([]int, len(nodes))
	j := make([]int, len(nodes))
	a := make([]int, len(nodes))
	for i, e := range edges {
		a[e.a]++
		a[e.b]++
		award[i] = 1
	}
	valid := func() bool {
		clear(b)
		clear(j)
		for i, e := range edges {
			b[e.a] += award[i]
			b[e.b] += 2 - award[i]
		}
		for i, e := range edges {
			if b[e.b] == 2-award[i] {
				j[e.a]++
			}
			if b[e.a] == award[i] {
				j[e.b]++
			}
		}
		for i, v := range nodes {
			if a[i] == 0 && v.red == 2 && v.leaves == 0 {
				continue
			}
			z := v.red - 3 - v.leaves + b[i]
			t := max(j[i]-v.leaves, 0)
			if j[i] == a[i] {
				t = max(0, t-1)
			}
			if z < 0 || t > b[i] || t > z {
				return false
			}
		}
		return true
	}
	if valid() {
		return true, true
	}
	var visit func(int) bool
	visit = func(i int) bool {
		if i == len(edges) {
			return valid()
		}
		for x := range 3 {
			award[i] = x
			if visit(i + 1) {
				return true
			}
		}
		return false
	}
	return visit(0), false
}

// Check the more restrictive flow test by enumerating subsets (19).
func hall(nodes []vertex, edges []link, a []int) bool {
	lower := make([]int, len(a))
	for i, d := range a {
		v := nodes[i]
		if v.red == 2 && d == 0 && v.leaves == 0 {
			continue
		}
		lower[i] = max(0, d-1-v.leaves) + max(0, 3+v.leaves-v.red)
	}
	for s := 1; s < 1<<len(a); s++ {
		free := 0
		for _, e := range edges {
			if s&((1<<e.a)|(1<<e.b)) != 0 {
				free += 2
			}
		}
		for m := s; m != 0; m &= m - 1 {
			free -= lower[bits.TrailingZeros(uint(m))]
		}
		if free < 0 {
			return false
		}
	}
	return true
}

// Independent test of the local optimization using arbitrary incident
// masks, including masks that cannot arise in any actual tree.
func slowLocal(v vertex, masks []uint16) bool {
	var visit func(i, b, j, lo, hi int) bool
	visit = func(i, b, j, lo, hi int) bool {
		if lo > hi || b > hi {
			return false
		}
		if i == len(masks) {
			return b >= lo && v.need(i, b, j)
		}
		for mask := masks[i]; mask != 0; mask &= mask - 1 {
			s := bits.TrailingZeros16(mask)
			h := s >> 2
			l, r := lo, hi
			if s&2 != 0 {
				l = max(l, h+1)
			} else {
				l = max(l, h)
				r = min(r, h)
			}
			if visit(i+1, b+h, j+1-(s&1), l, r) {
				return true
			}
		}
		return false
	}
	return visit(0, 0, 0, 0, 2*len(masks))
}

type totals struct{ count, even, matched, yes int }

func (c *totals) add(nodes []vertex, edges []link, f *forest) {
	want, equal := brute(nodes, edges)
	got := f.solve(nodes)
	sufficient := hall(nodes, edges, f.degree)
	if want != got || sufficient && !got {
		panic(fmt.Sprint(nodes, edges, want, got, sufficient))
	}
	c.count++
	if equal {
		c.even++
	}
	if sufficient {
		c.matched++
	}
	if got {
		c.yes++
	}
}

func (c totals) print(kind string, n, q int) {
	fmt.Printf("%s,%d,%d,%d,%d,%d,%d\n", kind, n, q, c.count, c.even, c.matched, c.yes)
}

func exhaustive(n int) {
	types := []vertex{{0, 0}, {1, 0}, {2, 0}, {2, 1}, {2, 2}, {3, 0}, {3, 1}, {3, 4}, {4, 2}, {5, 0}}
	var count [2]totals
	for mask := 0; mask < 1<<(n*(n-1)/2); mask++ {
		edges := []link{}
		bit := 0
		for i := range n {
			for j := 0; j < i; j++ {
				if mask>>bit&1 != 0 {
					edges = append(edges, link{i, j})
				}
				bit++
			}
		}
		f := build(n, edges)
		q := len(f.chords)
		if q >= len(count) {
			continue
		}
		nodes := make([]vertex, n)
		var visit func(int)
		visit = func(i int) {
			if i == n {
				count[q].add(nodes, edges, f)
				return
			}
			for _, v := range types {
				if f.degree[i]+v.red < 2 {
					continue
				}
				nodes[i] = v
				visit(i + 1)
			}
		}
		visit(0)
	}
	for q, c := range count {
		if c.count > 0 {
			c.print("labelled", n, q)
		}
	}
}

func random(rng *rand.Rand, q int) {
	var c totals
	for trial := 0; trial < 200; trial++ {
		n := 5 + rng.IntN(4)
		edges := make([]link, 0, n-1+q)
		seen := make(map[link]bool)
		for i := 1; i < n; i++ {
			e := link{i, rng.IntN(i)}
			seen[e] = true
			edges = append(edges, e)
		}
		for len(edges) < n-1+q {
			a, b := rng.IntN(n), rng.IntN(n)
			e := link{max(a, b), min(a, b)}
			if a == b || seen[e] {
				continue
			}
			seen[e] = true
			edges = append(edges, e)
		}
		f := build(n, edges)
		if len(f.chords) != q {
			panic("cycle rank")
		}
		nodes := make([]vertex, n)
		for i, d := range f.degree {
			nodes[i] = vertex{max(2-d, rng.IntN(7)), rng.IntN(2 + trial%3)}
		}
		c.add(nodes, edges, f)
	}
	c.print("random", 0, q)
}

func paths() {
	for l := 2; l <= 512; l++ {
		n := 2*l + 1
		edges := make([]link, 0, n-1)
		for i := 1; i < n; i++ {
			edges = append(edges, link{i - 1, i})
		}
		f := build(n, edges)
		nodes := make([]vertex, n)
		for k := 3; k <= 4; k++ {
			for i := range nodes {
				nodes[i] = vertex{3, k * (i % 2)}
			}
			if !f.solve(nodes) {
				panic("long path")
			}
			if l == 2 {
				ok, equal := brute(nodes, edges)
				if !ok || equal || hall(nodes, edges, f.degree) != (k == 3) {
					panic("strict witnesses")
				}
			}
		}
	}
}

func main() {
	fmt.Println("source,n,chords,cases,equal,hall,feasible")
	for n := 1; n <= 4; n++ {
		exhaustive(n)
	}
	rng := rand.New(rand.NewPCG(20261227, 1229))
	for q := range 4 {
		random(rng, q)
	}
	for trial := 0; trial < 20000; trial++ {
		n := rng.IntN(8)
		v := vertex{rng.IntN(8), rng.IntN(13)}
		m := make([]uint16, n)
		for i := range m {
			m[i] = uint16(rng.IntN(1 << 12))
		}
		if local(v, m) != slowLocal(v, m) {
			panic(fmt.Sprint("local", v, m))
		}
	}
	paths()
}
