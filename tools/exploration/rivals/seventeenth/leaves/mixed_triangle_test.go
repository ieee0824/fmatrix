package main

import (
	"math/bits"
	"os"
	"slices"
	"testing"
)

func triangles(g graph) [][3]int {
	var out [][3]int
	for i, a := range g {
		for x := a & ((1 << i) - 1); x != 0; x &= x - 1 {
			j := bits.TrailingZeros(uint(x))
			for y := a & g[j] & ((1 << j) - 1); y != 0; y &= y - 1 {
				out = append(out, [3]int{i, j, bits.TrailingZeros(uint(y))})
			}
		}
	}
	return out
}

// Complement of a matching, two universal vertices, the two six-point
// exceptions, and a deleted path. See TRIANGLE section 2.
func ordinaryForms(n int, visit func(graph, int)) {
	if n < 5 {
		return
	}
	multipart := func(parts []int) graph {
		g := make(graph, n)
		lo := 0
		for _, p := range parts {
			g.join(lo, lo+p, n)
			lo += p
		}
		return g
	}
	anyMarks := func(g graph) {
		ts := triangles(g)
		for i := range n {
			for j := range i {
				m := 1<<i | 1<<j
				for _, v := range ts {
					if m&(1<<v[0]|1<<v[1]|1<<v[2]) == 0 {
						visit(g, m)
						break
					}
				}
			}
		}
	}
	for missing := 0; missing <= n/2; missing++ {
		parts := []int{}
		for range missing {
			parts = append(parts, 2)
		}
		for range n - 2*missing {
			parts = append(parts, 1)
		}
		anyMarks(multipart(parts))
	}
	g := multipart([]int{n - 2, 1, 1})
	anyMarks(g)
	g.link(0, 1)
	visit(g, 3)
	if n == 6 {
		visit(multipart([]int{3, 2, 1}), 3)
		visit(multipart([]int{3, 1, 1, 1}), 3)
	}
	if n == 5 {
		g = make(graph, n)
		for i := range n {
			for j := range i {
				if i == 1 && j == 0 || i == 2 && j == 0 || i == 3 && j == 1 {
					continue
				}
				g.link(i, j)
			}
		}
		visit(g, 3)
	}
}

func passesPairs(g graph, marks int) bool {
	all := (1 << len(g)) - 1
	for i, a := range g {
		for j := range i {
			b := g[j]
			if a>>j&1 == 0 && a&b == 0 {
				return false
			}
			ij := 1<<i | 1<<j
			if a|b|ij != all && bits.OnesCount(uint(a&b)) > bits.OnesCount(uint(ij&marks))+2*(1-a>>j&1) {
				return false
			}
		}
	}
	return true
}

// Ordinary vertices form K_{p,q}. For q=1 produce all permitted
// intersection sizes of P and Q, not all their permutations.
func bipartiteForms(n int, visit func(graph, int)) {
	for q := 1; q <= 2; q++ {
		p := n - 2 - q
		if p < q {
			continue
		}
		base := make(graph, n)
		base.join(2, 2+p, n)
		add := func(a, b, uv int) {
			g := slices.Clone(base)
			for i := range n - 2 {
				if a>>i&1 != 0 {
					g.link(0, 2+i)
				}
				if b>>i&1 != 0 {
					g.link(1, 2+i)
				}
			}
			if uv != 0 {
				g.link(0, 1)
			}
			if p == 2 && q == 2 && !passesPairs(g, 3) {
				return
			}
			visit(g, 3)
		}
		z := 1 << p
		if q == 2 {
			if p == 2 {
				for a := 1; a < 16; a++ {
					if a&3 != 0 && a&12 != 0 {
						for b := range 16 {
							add(a, b, 0)
							add(a, b, 1)
						}
					}
				}
			} else {
				add(1|z, 1|2*z, 0)
				if p == 3 {
					add(1|z, 2|z, 0)
				}
				add(1|z, 3*z, 0)
			}
			continue
		}
		add(1|z, z-1, 0)
		if p <= 2 {
			add(2*z-1, z-1, 1)
		}
		for a := 1; a <= p; a++ {
			for b := 0; b <= p; b++ {
				for common := max(0, a+b-p); common <= min(a, b); common++ {
					if common > 1 && p != 2 {
						continue
					}
					P := (1 << a) - 1
					Q := (1 << common) - 1 | ((1<<(b-common))-1)<<a
					if (a <= 1 || a == p) && (b <= 1 || b == p) || p == 3 && common == 1 {
						add(z|P, z|Q, 0)
					}
					if common > 0 && (a != p || b != p || p > 2) {
						continue
					}
					if p >= 5 && a == 1 && b == 1 && common == 0 {
						continue
					}
					if (a <= 1 || a >= p-1) && (b <= 1 || b >= p-1) {
						add(z|P, z|Q, 1)
					}
				}
			}
		}
	}
}

func TestAllTriangles(t *testing.T) {
	hi := 8
	if os.Getenv("FMATRIX_NINE") == "1" {
		hi = 9
	}
	all := []graph{{0}}
	for n := 2; n <= hi; n++ {
		all = extend(all, n)
		if n < 3 {
			continue
		}
		forms := markedForms(n)
		extra := len(forms)
		insert := func(g graph, m int) { forms[canonical(g, m)] = false }
		ordinaryForms(n, insert)
		ordinary := len(forms) - extra
		bipartiteForms(n, insert)
		var graphs, checked, passes int
		for _, g := range all {
			if len(triangles(g)) == 0 {
				continue
			}
			full := true
			for i, a := range g {
				seen := 1<<i | a
				for x := a; x != 0; x &= x - 1 {
					seen |= g[bits.TrailingZeros(uint(x))]
				}
				if seen != (1<<n)-1 {
					full = false
					break
				}
			}
			if !full {
				continue
			}
			graphs++
			var h *model
			if n <= 7 {
				h = g.prepare()
			}
			d := pairDemands(g)
			for i := range g {
				for j := range i {
					checked++
					mark := 1<<i | 1<<j
					ok := meetsPair(d, mark)
					if h != nil {
						s := slices.Clone(h.degree)
						s[i]--
						s[j]--
						if ok != (h.radius(s) <= 2*n-2) {
							t.Fatal("height disagreement", g, mark)
						}
					}
					if !ok {
						continue
					}
					passes++
					key := canonical(g, mark)
					if _, found := forms[key]; !found {
						t.Fatalf("unknown n=%d g=%v marks=%d", n, g, mark)
					}
					forms[key] = true
				}
			}
		}
		for id, b := range forms {
			if !b {
				t.Errorf("rejected construction %v %v", n, id[:n])
			}
		}
		t.Log("triangles", n, graphs, checked, passes, ordinary, len(forms)-extra-ordinary, extra, len(forms))
	}
}
