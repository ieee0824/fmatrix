// The two comparison graphs have equal order and size but different
// independence numbers. These checks exercise the dense reduction on
// actual entries, then enumerate all remaining incidence directions.
package mixedrank

import (
	"math"
	"math/bits"
	"testing"
)

type edge struct{ u, v int }

func (e edge) hits(i int) bool { return e.u == i || e.v == i }
func graphs() [][]edge {
	return [][]edge{
		{{0, 1}, {1, 2}, {2, 0}, {3, 4}, {4, 5}, {5, 3}, {0, 3}, {1, 4}, {2, 5}},
		{{0, 3}, {0, 4}, {0, 5}, {1, 3}, {1, 4}, {1, 5}, {2, 3}, {2, 4}, {2, 5}},
	}
}

func hardMatrix(v int, edges []edge) ([]uint16, Shape) {
	m, b, u := len(edges), 8*v, 2*v-3
	n := b * b
	a := make([]uint16, n*n)
	for i := range b {
		for j := range b {
			for p := range b {
				for q := range b {
					x := uint16(1)
					switch {
					case i < v && j < m:
						if edges[j].hits(i) && p >= u+2*i && p < u+2*i+2 && q < 6 {
							x++
						}
					case i < v && j >= m:
						if q == i {
							x++
						}
					case i >= v && j < m:
						if p == u+2*v+j {
							x++
						}
						if i == v && p < u && q == 6 {
							x++
						}
					}
					a[(i*b+p)*n+j*b+q] = x
				}
			}
		}
	}
	return a, Shape{n, n, b, b}
}
func normalized(v int, edges []edge, chosen int) []bool {
	b := 8 * v
	mask := make([]bool, b*b)
	for i := range v {
		for j := range b {
			mask[i*b+j] = j >= len(edges) || !edges[j].hits(i) || chosen>>i&1 == 0
		}
	}
	return mask
}
func objective(v int, edges []edge, chosen int) (int, int) {
	m, b, u := len(edges), 8*v, 2*v-3
	r := b*(b+v) + 6*v + m*u
	p := b*(b*b+(b-1)*(b+v)) + 6*v*(2*b-3) + m*u*(2*b-v-3)
	p -= 3 * bits.OnesCount(uint(chosen))
	for _, e := range edges {
		if (chosen>>e.u)&(chosen>>e.v)&1 != 0 {
			p += 4
		}
	}
	return r, p
}

// Use the local ranks before the proof forces consistency at each
// vertex. One bit per incidence says whether its edge column owns it.
func residual(v int, edges []edge, assignment int) (int, int) {
	u, b := 2*v-3, 8*v
	owned := [6]int{}
	r := b * (b + v)
	p := b * (b*b + (b-1)*(b+v))
	for j, e := range edges {
		x, y := (assignment>>(2*j))&1, (assignment>>(2*j+1))&1
		owned[e.u] += 1 - x
		owned[e.v] += 1 - y
		m := x + y
		r += u + 2*m
		p += (u + 2*m) * (2*b - v - 3 + m)
	}
	for _, d := range owned {
		if d > 0 {
			r += 6
			p += 6 * (2*b - 6 + d)
		}
	}
	return r, p
}
func TestCubicGraphs(t *testing.T) {
	const v = 6
	for j, edges := range graphs() {
		best, rank, many := math.MaxInt, math.MaxInt, 0
		for mask := 0; mask < 1<<(2*len(edges)); mask++ {
			r, p := residual(v, edges, mask)
			if p < best {
				best, many = p, 0
			}
			if p == best {
				many++
			}
			rank = min(rank, r)
		}
		predicted, ties := math.MaxInt, 0
		for s := range 1 << v {
			c := 0
			for k, e := range edges {
				c |= (s >> e.u & 1) << (2 * k)
				c |= (s >> e.v & 1) << (2*k + 1)
			}
			r, p := objective(v, edges, s)
			rr, pp := residual(v, edges, c)
			if r != rank || r != rr || p != pp {
				t.Fatal("residual", s, c, r, rr, p, pp)
			}
			if p < predicted {
				predicted, ties = p, 0
			}
			if p == predicted {
				ties++
			}
		}

		if rank != 2709 || best != 242805-3*j || predicted != best || ties != many {
			t.Fatal("optimum", j, best, many, predicted, ties)
		}
		a, s := hardMatrix(v, edges)
		g, err := field(a, s)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []int{0, 1, 5, 7, 21, 63} {
			r, p := objective(v, edges, q)
			got, value := g.score(normalized(v, edges, q))
			if got != r || value != p {
				t.Fatal("concrete ranks", q, r, p, got, value)
			}
		}
		t.Log("graph", j, "residual masks", 1<<(2*len(edges)), "minimum rank", rank, "minimum cost", best, "optimizers", many)
	}
}
