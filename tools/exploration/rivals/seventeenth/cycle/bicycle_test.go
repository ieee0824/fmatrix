package main

import (
	"math/bits"
	"strings"
	"testing"
)

// A connected graph with n+1 edges contains a theta iff some edge
// lies on at least two distinct simple cycles. Count simple paths
// after deleting that edge. This uses no reduction to kernel shapes.
func twoType(g []int) string {
	for i, all := range g {
		for y := all & (1<<i - 1); y != 0; y &= y - 1 {
			j := bits.TrailingZeros(uint(y))
			var paths func(int, int) int
			paths = func(u, seen int) int {
				if u == j {
					return 1
				}
				ways := 0
				for next := g[u] &^ seen; next != 0; next &= next - 1 {
					v := bits.TrailingZeros(uint(next))
					if u == i && v == j {
						continue
					}
					ways += paths(v, seen|1<<v)
					if ways >= 2 {
						break
					}
				}
				return ways
			}
			if paths(i, 1<<i) >= 2 {
				return "theta"
			}
		}
	}
	return "bar"
}

func bicycleWitness(how string) ([]int, int) {
	var g []int
	red := 0
	connect := func(u, v int) {
		if u == v || g[u]>>v&1 == 1 {
			panic("non-simple witness")
		}
		g[u] |= 1 << v
		g[v] |= 1 << u
	}
	roots := func(text string) []int {
		var path, stack []int
		for _, c := range text {
			if c == '.' {
				stack = stack[:len(stack)-1]
				continue
			}
			v := len(g)
			g = append(g, 0)
			if c == 'R' {
				red |= 1 << v
			}
			if len(stack) > 0 {
				connect(stack[len(stack)-1], v)
			} else {
				path = append(path, v)
			}
			stack = append(stack, v)
		}
		if len(stack) != 0 {
			panic("invalid tree")
		}
		for j := 1; j < len(path); j++ {
			connect(path[j-1], path[j])
		}
		return path
	}
	attach := func(a, b int, part string) {
		seq := roots(part)
		if len(seq) == 0 {
			connect(a, b)
			return
		}
		connect(a, seq[0])
		connect(seq[len(seq)-1], b)
	}
	parts := strings.Split(how, "|")
	if len(parts) == 5 {
		a, b := roots(parts[0])[0], roots(parts[4])[0]
		for _, s := range parts[1:4] {
			attach(a, b, s)
		}
	} else {
		c := roots(parts[1])
		attach(c[0], c[0], parts[0])
		attach(c[len(c)-1], c[len(c)-1], parts[2])
	}
	return g, red
}

func checkBicycle(t *testing.T, n, r, limit int, kind string, ok bool) {
	t.Helper()
	p := problem{target: key{r, n - r}, threshold: limit}
	how, d := p.twoCycles(kind)
	if (d >= 0) != ok {
		t.Fatalf("n=%d r=%d limit=%d %s found=%d %s", n, r, limit, kind, d, how)
	}
	if d < 0 {
		return
	}
	g, red := bicycleWitness(how)
	twice := 0
	for _, v := range g {
		twice += bits.OnesCount(uint(v))
	}
	if d > limit || len(g) != n || bits.OnesCount(uint(red)) != r || twice != 2*(n+1) || twoType(g) != kind || distance(g, red) != d {
		t.Fatal("invalid witness", n, r, limit, kind, d, how)
	}
}

func TestAllSmallBicycles(t *testing.T) {
	// For a fixed r we may label the occupied vertices 0..r-1.
	for n := 4; n <= 7; n++ {
		q := n * (n - 1) / 2
		best := make([]map[string]int, n/2+1)
		for j := range best {
			best[j] = map[string]int{}
		}
		g := make([]int, n)
		seen := 0
		for mask := 0; mask < 1<<q; mask++ {
			if bits.OnesCount(uint(mask)) != n+1 {
				continue
			}
			clear(g)
			k := 0
			for i := range n {
				for j := range i {
					if mask>>k&1 != 0 {
						g[i] |= 1 << j
						g[j] |= 1 << i
					}
					k++
				}
			}
			if distance(g, 1) < 0 {
				continue
			}
			seen++
			kind := twoType(g)
			for r := 2; r <= n/2; r++ {
				d := distance(g, (1<<r)-1)
				if best[r][kind] == 0 || d < best[r][kind] {
					best[r][kind] = d
				}
			}
		}
		for r := 2; r <= n/2; r++ {
			for _, kind := range []string{"theta", "bar"} {
				m := best[r][kind]
				if m == 0 {
					checkBicycle(t, n, r, n*n, kind, false)
					continue
				}
				checkBicycle(t, n, r, m, kind, true)
				checkBicycle(t, n, r, m-1, kind, false)
			}
		}
		t.Log("connected", n, seen, best)
	}
}

func TestFiveTwoCycleWitnesses(t *testing.T) {
	for _, r := range []int{4, 5} {
		for m := 2*r + 1; m <= 2*r+2; m++ {
			checkBicycle(t, r+m, r, 2*r-2, "theta", true)
		}
	}
}
