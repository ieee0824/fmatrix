package main

import (
	"math/bits"
	"testing"
)

// Enumerate the actual occupied sets. This reference knows nothing about
// transport, potential values, tree decomposition or dominance.
func distance(graph []int, start int) int {
	r, n := bits.OnesCount(uint(start)), len(graph)
	ways := 1
	for j := 1; j <= r; j++ {
		ways = ways * (n - j + 1) / j
	}
	dist := make(map[int]int, ways)
	dist[start] = 0
	queue := make([]int, 1, ways)
	queue[0] = start
	for i := 0; i < len(queue); i++ {
		mask := queue[i]
		for x := mask; x != 0; x &= x - 1 {
			src := bits.TrailingZeros(uint(x))
			for y := graph[src] &^ mask; y != 0; y &= y - 1 {
				next := mask ^ (1 << src) ^ (y & -y)
				if _, ok := dist[next]; !ok {
					dist[next] = dist[mask] + 1
					queue = append(queue, next)
				}
			}
		}
	}
	if len(queue) != ways {
		return -1
	}
	return dist[queue[len(queue)-1]]
}

func materialize(witness string) ([]int, int, []int) {
	var adjacency, stack, cycle []int
	mask := 0
	for _, c := range witness {
		if c == '.' {
			stack = stack[:len(stack)-1]
			continue
		}
		v := len(adjacency)
		adjacency = append(adjacency, 0)
		if c == 'R' {
			mask |= 1 << v
		}
		if len(stack) == 0 {
			cycle = append(cycle, v)
		} else {
			parent := stack[len(stack)-1]
			adjacency[v] |= 1 << parent
			adjacency[parent] |= 1 << v
		}
		stack = append(stack, v)
	}
	for i, v := range cycle {
		w := cycle[(i+1)%len(cycle)]
		adjacency[v] |= 1 << w
		adjacency[w] |= 1 << v
	}
	return adjacency, mask, cycle
}

func solveAndCheck(t *testing.T, n, r, threshold int) bool {
	t.Helper()
	p := problem{target: key{r, n - r}, threshold: threshold}
	x, steps := p.solve()
	if steps < 0 {
		return false
	}
	g, a, cycle := materialize(x.how)
	if len(cycle) < 3 || len(cycle) != x.length || len(g) != n || bits.OnesCount(uint(a)) != r ||
		distance(g, a) != steps || steps > threshold {
		t.Fatal(n, r, x.how, steps)
	}
	return true
}

func TestAllSmallGraphs(t *testing.T) {
	// Relabelling lets the first r vertices be occupied without loss.
	for n := 4; n <= 7; n++ {
		pairs := n * (n - 1) / 2
		for r := 2; r <= n/2; r++ {
			best := n * n
			fixed := map[int]int{}
			g := make([]int, n)
			// All simple graphs with n edges, skipping disconnected ones.
			for mask := 0; mask < 1<<pairs; mask++ {
				if bits.OnesCount(uint(mask)) != n {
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
				d := distance(g, (1<<r)-1)
				if d >= 0 {
					best = min(best, d)
					length := coreSize(g)
					if fixed[length] == 0 || fixed[length] > d {
						fixed[length] = d
					}
				}
			}
			if best == n*n || solveAndCheck(t, n, r, best-1) || !solveAndCheck(t, n, r, best) {
				t.Fatal(n, r, best)
			}
			for length := 3; length <= n; length++ {
				val := fixed[length]
				if val == 0 {
					t.Fatal(length)
				}
				for threshold := val - 1; threshold <= val; threshold++ {
					p := problem{target: key{r, n - r}, threshold: threshold}
					witness, got := p.limited(length, 0)
					if (got >= 0) != (threshold == val) {
						t.Fatal(n, r, length, threshold, val, got)
					}
					if got >= 0 {
						g, a, loop := materialize(witness.how)
						if len(loop) != length || distance(g, a) != got || got != val {
							t.Fatal("fixed", n, r, witness)
						}
					}
				}
			}
			t.Log(n, r, best)
		}
	}
}

func TestKnownCycleBounds(t *testing.T) {
	// The star with one additional root edge at n=3r-1, and a
	// cycle of r roots each with two leaves at n=3r for r=3..5.
	for r := 3; r <= 5; r++ {
		for _, n := range []int{3*r - 1, 3 * r} {
			if !solveAndCheck(t, n, r, 2*r-2) {
				t.Fatal(n, r)
			}
		}
	}
}

// Check each step of the dual transfer against BFS on every word of
// two colours around a cycle with at most one leaf per vertex.
func TestDualTransfer(t *testing.T) {
	cases := 0
	for size := 3; size <= 6; size++ {
		for code := 0; code < 1<<(2*size); code++ {
			var word string
			var k key
			var x path
			p := problem{threshold: 10000}
			var blocks []branch
			var keys []key
			for i := range size {
				a := code >> (2 * i) & 1
				leaf := code >> (2*i + 1) & 1
				u := key{a, 1 + leaf - a}
				k = key{k.red + u.red, k.blue + u.blue}
				c := "B"
				if a == 1 {
					c = "R"
				}
				f := []int{0, 0}
				if leaf == 1 {
					c += "B."
					f = []int{0, 1, 1}
				}
				c += "."
				word += c
				blocks = append(blocks, branch{f, c})
				keys = append(keys, u)
			}
			if k.red < 1 || k.red > k.blue {
				continue
			}
			p.target = k
			x = path{scores: [][]int{blocks[0].f[:min(k.red+1, len(blocks[0].f))]}, length: 1}
			cursor := keys[0]
			for i := 1; i < size; i++ {
				u := keys[i]
				cursor = key{cursor.red + u.red, cursor.blue + u.blue}
				var ok bool
				x, ok = p.extend(cursor, x, u, blocks[i])
				if !ok {
					t.Fatal("unexpected pruning")
				}
			}
			got := max(x.scores[0][k.red], x.scores[1][k.red], x.scores[2][k.red])
			g, initial, _ := materialize(word)
			if want := distance(g, initial); got != want {
				t.Fatal(word, got, want)
			}
			cases++
		}
	}
	t.Log("matched coloured cycles", cases)
}
