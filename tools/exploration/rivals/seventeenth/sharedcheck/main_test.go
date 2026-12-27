package main

import (
	"math/bits"
	"math/rand/v2"
	"testing"
)

func (c *core) bfs() int {
	n := c.r
	adj := make([]int, c.r)
	copy(adj, c.red[:c.r])
	add := func(mask int) {
		for x := mask; x != 0; x &= x - 1 {
			adj[bits.TrailingZeros(uint(x))] |= 1 << n
		}
		n++
		adj = append(adj, mask)
	}
	for _, s := range c.shared {
		add(s)
	}
	for i := range c.r {
		for range c.leaves[i] {
			add(1 << i)
		}
	}
	start := 1<<c.r - 1
	dist := map[int]int{start: 0}
	q := []int{start}
	for head := 0; head < len(q); head++ {
		z := q[head]
		for a := z; a != 0; a &= a - 1 {
			u := bits.TrailingZeros(uint(a))
			for b := adj[u] &^ z; b != 0; b &= b - 1 {
				v := bits.TrailingZeros(uint(b))
				state := z ^ (1 << u) ^ (1 << v)
				if _, ok := dist[state]; ok {
					continue
				}
				dist[state] = dist[z] + 1
				q = append(q, state)
			}
		}
	}
	return dist[q[len(q)-1]]
}

func TestBlueHeights(t *testing.T) {
	rng := rand.New(rand.NewPCG(91118, 1263))
	var checked int
	for r := 3; r <= 5; r++ {
		for range 160 {
			c := core{r: r}
			m := r + 1 + rng.IntN(3)
			for i := 1; i < r; i++ {
				j := rng.IntN(i)
				if rng.IntN(3) == 0 {
					c.red[i] |= 1 << j
					c.red[j] |= 1 << i
				} else {
					c.shared = append(c.shared, 1<<i|1<<j)
				}
			}
			for i := len(c.shared); i < m; i++ {
				mask := rng.IntN((1<<r)-1) + 1
				if rng.IntN(2) == 0 {
					mask &= -mask
				}
				if bits.OnesCount(uint(mask)) == 1 {
					c.leaves[bits.TrailingZeros(uint(mask))]++
				} else {
					c.shared = append(c.shared, mask)
				}
			}
			if !c.connected() {
				t.Fatal("construction")
			}
			got := c.fullProof(1000000)
			exact := c.bfs()
			if got != exact || c.shortProof(c.peaks()) && exact < 2*r-1 {
				t.Fatal(c, got, exact)
			}
			checked++
		}
	}
	t.Log("full heights versus direct slides", checked)
}

func TestSmallShared(t *testing.T) {
	for r := 3; r <= 4; r++ {
		for e := r - 1; e <= 5; e++ {
			z := search(r, e)
			if z.placements == 0 || z.maxD != min(r, r*(r-1)-e+1) || z.maxH != e {
				t.Fatal(r, e, z)
			}
		}
	}
}
