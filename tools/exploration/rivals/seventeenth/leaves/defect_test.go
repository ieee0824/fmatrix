package main

import (
	"math/big"
	"math/bits"
	"slices"
	"testing"
)

// Classify the only possible surplus in DEFECT_TWO. First test just the
// necessary degrees in sections 1-4, then test the sharper star condition.
func (h *model) surplus(s []int) (any, shape, star bool) {
	first := -1
	for i, v := range s {
		if v > h.degree[i] {
			if first >= 0 {
				return true, false, false
			}
			first = i
		}
	}
	x := first
	if x < 0 {
		return false, false, false
	}
	if h.degree[x] != 1 || s[x] != 2 {
		return true, false, false
	}
	u := bits.TrailingZeros(uint(h.g[x]))
	if h.degree[u] != len(s)-1 || s[u] != h.degree[u]-3 {
		return true, false, false
	}
	for i := range s {
		if i != x && i != u && s[i] != h.degree[i] {
			return true, false, false
		}
	}
	return true, true, h.twice == 2*len(s)-2
}

// For a connected graph, a 1-Lipschitz height is a translate of minus
// distance to its maxima iff every lower vertex can step one level up.
func (h *model) cones() *model {
	small := &model{g: h.g, degree: h.degree}
outer:
	for _, p := range h.labels {
		for i, adj := range h.g {
			if p.value[i] == p.peak {
				continue
			}
			found := false
			for x := adj; x != 0; x &= x - 1 {
				if p.value[bits.TrailingZeros(uint(x))] > p.value[i] {
					found = true
					break
				}
			}
			if !found {
				continue outer
			}
		}
		small.labels = append(small.labels, p)
	}
	return small
}

func (h *model) singletonViolation(s []int) bool {
	for i, v := range s {
		extra := v - h.degree[i] - 1
		if extra < 0 {
			continue
		}
		score := v + 1
		var rest [7]int
		for j, u := range s {
			if h.g[i]>>j&1 != 0 {
				score += u
			} else if i != j {
				rest[j] = u
			}
		}
		slices.Sort(rest[:])
		for k := range extra {
			score += rest[len(rest)-1-k]
		}
		if score >= len(s) {
			return true
		}
	}
	return false
}

func TestDeficitTwo(t *testing.T) {
	type counts struct{ graphs, total, outside, stars int }
	want := [...]counts{3: {2, 10, 0, 0}, 4: {9, 127, 41, 3},
		5: {61, 6863, 5982, 4}, 6: {787, 939000, 922856, 5}}
	for n := 3; n <= 6; n++ {
		var got counts
		for mask := range 1 << (n * (n - 1) / 2) {
			g := decode(n, mask)
			ordered := true
			for i := 1; i < n; i++ {
				if bits.OnesCount(uint(g[i-1])) > bits.OnesCount(uint(g[i])) {
					ordered = false
					break
				}
			}
			if !ordered {
				continue
			}
			h := g.prepare()
			if h == nil {
				continue
			}
			got.graphs++
			cones := h.cones()
			if len(cones.labels) != (1<<n)-1 {
				t.Fatal("distance witnesses", g)
			}
			s := make([]int, n)
			var assign func(int, int)
			assign = func(i, left int) {
				if i < n {
					hi := n - 2
					if h.degree[i] == n-1 {
						hi++
					}
					for x := max(0, left-(n-1)*(n-1-i)); x <= min(hi, left); x++ {
						s[i] = x
						assign(i+1, left-x)
					}
					return
				}
				if left != 0 {
					return
				}
				got.total++
				any, shape, star := h.surplus(s)
				if !any {
					return
				}
				if !shape {
					got.outside++
					if !h.singletonViolation(s) && cones.radius(s) < 2*n-1 {
						t.Fatalf("missed witness %v %v", g, s)
					}
				}
				if star {
					got.stars++
				}
				// Also re-evaluate the complete integer dual on *all* cases
				// with a surplus, independently of the rejection shortcuts.
				if d := h.radius(s); d < 2*n-2 || (d == 2*n-2) != star {
					t.Fatalf("wrong exception %v %v %d", g, s, d)
				}
			}
			assign(0, h.twice-2)
		}
		t.Log(n, got)
		if got != want[n] {
			t.Fatalf("r=%d counts %+v, want %+v", n, got, want[n])
		}
	}
}

// A separate token-space BFS, with no reliance on transport duality.
func TestSharpDeficitExamples(t *testing.T) {
	for n := 4; n <= 7; n++ {
		for _, star := range []bool{false, true} {
			g := make(graph, 3*n-4)
			next := n
			for i := range n {
				num := 1
				if i == 0 {
					num = n - 3
					if star {
						num--
					}
				} else {
					parent := 0
					if i == 2 && !star {
						parent = 1
					}
					g.link(i, parent)
					if star && i == 1 {
						num++
					}
				}
				for range num {
					g.link(i, next)
					next++
				}
			}
			start := (1 << n) - 1
			dist := map[int]int{start: 0}
			q := []int{start}
			for j := 0; j < len(q); j++ {
				c := q[j]
				for x := c; x != 0; x &= x - 1 {
					i := bits.TrailingZeros(uint(x))
					for y := g[i] &^ c; y != 0; y &= y - 1 {
						to := (c &^ (1 << i)) | (y & -y)
						if _, ok := dist[to]; !ok {
							dist[to] = dist[c] + 1
							q = append(q, to)
						}
					}
				}
			}
			want := new(big.Int).Binomial(int64(len(g)), int64(n)).Int64()
			if next != len(g) || int64(len(q)) != want || dist[q[len(q)-1]] != 2*n-2 {
				t.Fatal("BFS", n, star, len(q), dist[q[len(q)-1]])
			}
		}
	}
}
