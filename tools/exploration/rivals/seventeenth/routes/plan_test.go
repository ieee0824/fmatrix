package main

import (
	"bytes"
	"math/big"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Follow every legal slide on the full graph, not a matching on the
// root graph. Check every shortest distance, every compiled move and all
// four values. The orbit must contain the entire constant-weight layer.
func allTargets(t *testing.T, g *layout) int {
	t.Helper()
	if g.n > 22 {
		t.Fatal("too large for test oracle")
	}
	start := bit(g.r) - 1
	d := map[uint64]int{start: 0}
	queue := []uint64{start}
	input := make([][4]int8, g.n)
	for j := range input {
		input[j] = [4]int8{int8(j * 91), int8(127 - 255*(j&1)), -128, 127}
	}
	p := g.prepare(input)
	best := 0
	for i := 0; i < len(queue); i++ {
		x := queue[i]
		best = max(best, d[x])
		var goals []int
		for y := x; y != 0; y &= y - 1 {
			goals = append(goals, bits.TrailingZeros64(y))
		}
		code := g.route(goals)
		if int(code[0]) != d[x] {
			t.Fatal(g.r, g.n, x, int(code[0]), d[x])
		}
		g.verify(code, goals)
		if p.multiply(code) != direct(input, goals) {
			t.Fatal("product", x)
		}
		slices.Reverse(goals)
		if !bytes.Equal(code, g.route(goals)) {
			t.Fatal("order")
		}
		for _, a := range g.pair {
			m := bit(int(a.u)) | bit(int(a.v))
			if x&m == 0 || x&m == m {
				continue
			}
			z := x ^ m
			if _, found := d[z]; found {
				continue
			}
			d[z] = d[x] + 1
			queue = append(queue, z)
		}
	}
	if int64(len(d)) != new(big.Int).Binomial(int64(g.n), int64(g.r)).Int64() {
		t.Fatal("connectedness")
	}
	if g.n >= 2*g.r && g.allCenters() != best {
		t.Fatal("diameter", best, g.allCenters())
	}
	return len(d)
}

func TestEveryTarget(t *testing.T) {
	total := 0
	for _, kind := range []string{"star", "slow", "plus", "cycle", "dense"} {
		g := build(kind, 5)
		total += allTargets(t, g)
		g.four()
		d, _ := g.witness(kind)
		if d != g.allCenters() {
			t.Fatal(kind, d)
		}
	}
	// All leaf multiplicities 0..3 at a path, a triangle, a square
	// and a diamond, including cases with fewer leaves than roots.
	for _, a := range [][]uint64{{2, 5, 2}, {6, 5, 3}, {10, 5, 10, 5}, {14, 5, 11, 5}} {
		for k := range 1 << (2 * len(a)) {
			z := make([]int, len(a))
			for i := range z {
				z[i] = k >> (2 * i) & 3
			}
			total += allTargets(t, makeLayout(a, z))
		}
	}
	t.Log("all targets", total)
}

func TestFourFamilies(t *testing.T) {
	rng := rand.New(rand.NewPCG(1511, 77219))
	for _, kind := range []string{"star", "slow", "plus", "cycle", "dense"} {
		for r := 5; r <= 17; r++ {
			if kind == "dense" && r >= 17 {
				break
			}
			g := build(kind, r)
			q := r * (r - 1) / 2
			sets := r + q + r*(r-1)*(r-2)/6 + r*(r-1)*(r-2)*(r-3)/24
			if g.four() != sets {
				t.Fatal(kind, r, "four")
			}
			d, w := g.witness(kind)
			if h := g.allCenters(); d != h {
				t.Fatal(kind, r, d, h)
			}
			if len(g.pair) != (g.n-r)*3/2+1 {
				t.Fatal("one more edge")
			}
			for i := range 257 {
				target := w
				if i != 0 {
					target = rng.Perm(g.n)[:r]
				}
				code := g.route(target)
				if int(code[0]) > d || (i == 0 && int(code[0]) != d) {
					t.Fatal(kind, r, "route")
				}
				g.verify(code, target)
			}
		}
	}
}

func TestStarDepth(t *testing.T) {
	for r := 5; r <= 14; r++ {
		g := build("star", r)
		for q := 0; q <= r-2; q++ {
			z := slices.Clone(g.leaves)
			z[0] = r - 1 - q
			model := makeLayout(g.adj, z)
			if x := model.allCenters(); x != 2*r-2-q/2 {
				t.Fatal(r, q, x)
			}
		}
	}
}
