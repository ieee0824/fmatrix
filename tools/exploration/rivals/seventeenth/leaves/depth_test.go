package main

import (
	"math/bits"
	"os"
	"testing"
)

// A single high root and the others at zero already forces
// D>=r-1+min(r,s_i) since there are at least r leaves. Enumerate every
// assignment that survives that bound. All graph orbits, but no
// symmetry reduction on leaf multiplicity vectors.
func (h *model) probeDepth(t *testing.T, q int) (tested, eqStar int) {
	n, m := len(h.g), h.twice-q
	want := 2*n - 2 - q/2
	cap := want - n
	if q == 2 {
		cap++
	} // include equality to check uniqueness
	if m < n || want <= n && q != 2 || cap*n < m {
		return
	}
	s := make([]int, n)
	var visit func(int, int)
	visit = func(i, left int) {
		if i < n {
			for a := max(0, left-(n-i-1)*cap); a <= min(cap, left); a++ {
				s[i] = a
				visit(i+1, left-a)
			}
			return
		}
		tested++
		// Stop at the first height meeting the desired lower bound.
		for k := range h.labels {
			p := &h.labels[k]
			hist := p.root
			for j, v := range s {
				hist[p.value[j]+1] += v
			}
			value, remaining := -p.sum, n
			for j := p.peak + 1; j >= 0 && remaining != 0; j-- {
				take := min(remaining, hist[j])
				value += j * take
				remaining -= take
			}
			if value > want || value == want && q != 2 {
				return
			}
		}
		d := h.radius(s)
		if d < want {
			t.Fatalf("r=%d q=%d e=%d g=%v s=%v D=%d want >=%d", n, q, h.twice/2, h.g, s, d, want)
		}
		if q == 2 {
			hubs := 0
			for j, deg := range h.degree {
				if deg == n-1 && s[j] == deg-2 {
					hubs++
					continue
				}
				if deg != 1 || s[j] != 1 {
					t.Fatal("another equality", h.g, s, d)
				}
			}
			if hubs != 1 {
				t.Fatal("unidentified star", h.g, s, d)
			}
			eqStar++
		}
	}
	visit(0, m)
	return
}

func TestDepthFrontier(t *testing.T) {
	top := 6
	if os.Getenv("FMATRIX_DEPTH7") != "" {
		top = 7
	}
	for n := 4; n <= top; n++ {
		seen := make([]bool, 1<<(n*(n-1)/2))
		counts := make([]int, 2*n)
		stars, graphs := 0, 0
		for code := range seen {
			if seen[code] || bits.OnesCount(uint(code)) < n-1 {
				continue
			}
			g := decode(n, code)
			relabel(g, func(z int, _ []int) { seen[z] = true })
			h := g.prepare()
			if h == nil {
				continue
			}
			graphs++
			for q := 2; q <= min(h.twice-n, 2*n-5); q++ {
				probes, special := h.probeDepth(t, q)
				counts[q] += probes
				stars += special
			}
		}
		if stars != 1 || graphs != []int{0, 0, 0, 0, 6, 21, 112, 853}[n] {
			t.Fatal(n, graphs, stars)
		}
		t.Log("r, graphs, visited q>=2, star", n, graphs, counts[2:2*n-4], stars)
	}
}
