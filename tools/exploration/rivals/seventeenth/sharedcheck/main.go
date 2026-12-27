// Enumerate all labelled red graphs and multisets of shared blue
// neighbourhoods of a given cost. There are no blue-blue edges.
// Only the height dual is used, with no contraction or proof-specific
// assumptions about degrees, cycles or the locations of leaves.
package main

import (
	"flag"
	"fmt"
	"math/bits"
)

const limit = 8

type counts struct {
	cores, placements, short, long int64
	maxH, maxD                     int
}

type core struct {
	r           int
	red, within [limit]int
	shared      []int
	leaves      [limit]int
}

func (c *core) connected() bool {
	c.within = c.red
	for _, s := range c.shared {
		for x := s; x != 0; x &= x - 1 {
			i := bits.TrailingZeros(uint(x))
			c.within[i] |= s &^ (1 << i)
		}
	}
	seen, next := 0, 1
	for next != 0 {
		z := bits.TrailingZeros(uint(next))
		seen |= 1 << z
		next = (next | c.within[z]) &^ seen
	}
	return seen == 1<<c.r-1
}

type peak struct{ top, near, hi, mid, required int }

func (c *core) peaks() []peak {
	r := c.r
	all := 1 << r
	p := make([]peak, 0, all-1)
	total := make([]int, all)
	for _, s := range c.shared {
		total[s]++
	}
	for i := range r {
		for mask := range all {
			if mask>>i&1 != 0 {
				total[mask] += total[mask&^(1<<i)]
			}
		}
	}
	for m := 1; m < all; m++ {
		near := m
		for z := m; z != 0; z &= z - 1 {
			near |= c.red[bits.TrailingZeros(uint(z))]
		}
		k := bits.OnesCount(uint(m))
		b := bits.OnesCount(uint(near))
		if k+b > r+1 {
			continue
		}
		p = append(p, peak{m, near, total[m], total[near] + k, r + k + b - 1})
	}
	return p
}

// Roots in C have height two, red neighbours one and others zero.
// Every blue height is one plus the minimum of its neighbours. With
// m>=r there are at least r points at height one or higher.
func (c *core) shortProof(peaks []peak) bool {
	r := c.r
	for _, p := range peaks {
		top, mid := p.hi, p.mid
		for x := p.top; x != 0; x &= x - 1 {
			top += c.leaves[bits.TrailingZeros(uint(x))]
		}
		if top+r < p.required {
			continue
		}
		for x := p.near; x != 0 && mid < r; x &= x - 1 {
			mid += c.leaves[bits.TrailingZeros(uint(x))]
		}
		if min(r, top)+min(r, mid) >= p.required {
			return true
		}
	}
	return false
}

func (c *core) score(h [limit]int) int {
	var bins [2*limit + 3]int
	sum := 0
	for i := range c.r {
		bins[h[i]]++
		bins[h[i]+1] += c.leaves[i]
		sum -= h[i]
	}
	for _, edge := range c.shared {
		lo := 2 * limit
		for x := edge; x != 0; x &= x - 1 {
			lo = min(lo, h[bits.TrailingZeros(uint(x))])
		}
		bins[lo+1]++
	}
	left := c.r
	for i := len(bins) - 1; i >= 0 && left > 0; i-- {
		v := min(left, bins[i])
		left -= v
		sum += v * i
	}
	return sum
}

// In a connected bipartite projection adjacent red endpoints are
// at distance 1 (red edge) or <=2 (shared blue). Fixing one red height
// leaves at most 5^(r-1) vectors. Increasing a blue height to its maximum
// cannot decrease the objective.
func (c *core) fullProof(want int) int {
	r := c.r
	var order, h [limit]int
	seen := 1
	for j := 1; j < r; j++ {
		for i := range r {
			if seen>>i&1 == 0 && c.within[i]&seen != 0 {
				order[j] = i
				seen |= 1 << i
				break
			}
		}
	}
	// Shift the minimum height to zero only at a complete assignment.
	best := 0
	var visit func(int, int)
	visit = func(pos, marked int) {
		if pos == r {
			x := h
			low := 0
			for i := range r {
				low = min(low, x[i])
			}
			for i := range r {
				x[i] -= low
			}
			best = max(best, c.score(x))
			return
		}
		v := order[pos]
		lo, hi := -2*r, 2*r
		for y := marked & c.within[v]; y != 0; y &= y - 1 {
			i := bits.TrailingZeros(uint(y))
			w := 2
			if c.red[v]>>i&1 != 0 {
				w = 1
			}
			lo = max(lo, h[i]-w)
			hi = min(hi, h[i]+w)
		}
		for a := lo; a <= hi && best < want; a++ {
			h[v] = a
			visit(pos+1, marked|1<<v)
		}
	}
	visit(1, 1)
	return best
}

func (c *core) assignments(e int, z *counts) {
	if !c.connected() {
		return
	}
	r := c.r
	leaves := 2*e + 1 - len(c.shared)
	if leaves < 0 || leaves > r*(r-1) {
		return
	}
	z.cores++
	candidates := c.peaks()
	large := 0
	for _, s := range c.shared {
		large = max(large, bits.OnesCount(uint(s)))
	}
	var distribute func(int, int)
	distribute = func(i, left int) {
		if i == r {
			z.placements++
			if c.shortProof(candidates) {
				z.short++
				return
			}
			if c.fullProof(2*r-1) < 2*r-1 {
				panic(fmt.Sprintf("counterexample: %+v", c))
			}
			z.long++
			return
		}
		for n := max(0, left-(r-1)*(r-1-i)); n <= min(r-1, left); n++ {
			c.leaves[i] = n
			distribute(i+1, left-n)
		}
	}
	distribute(0, leaves)
	z.maxH = max(z.maxH, len(c.shared))
	z.maxD = max(z.maxD, large)
}

func search(r, e int) counts {
	if r < 3 || r > limit || e < r-1 {
		panic("parameter range")
	}
	var z counts
	c := core{r: r}
	var shared func(int, int)
	shared = func(first, left int) {
		if left == 0 {
			c.assignments(e, &z)
			return
		}
		for s := first; s < 1<<r; s++ {
			v := bits.OnesCount(uint(s)) - 1
			if v <= 0 || v > left {
				continue
			}
			c.shared = append(c.shared, s)
			shared(s, left-v)
			c.shared = c.shared[:len(c.shared)-1]
		}
	}
	for mask := 0; mask < 1<<(r*(r-1)/2); mask++ {
		cost := bits.OnesCount(uint(mask))
		if cost > e {
			continue
		}
		c.red = [limit]int{}
		p := 0
		for i := range r {
			for j := 0; j < i; j++ {
				if mask>>p&1 != 0 {
					c.red[i] |= 1 << j
					c.red[j] |= 1 << i
				}
				p++
			}
		}
		shared(3, e-cost)
	}
	if z.short+z.long != z.placements {
		panic("accounting")
	}
	return z
}

func main() {
	large := flag.Bool("large", false, "include additional five and six root enumerations")
	flag.Parse()
	fmt.Println("roots,e,m,connected_cores,assignments,three_levels,more_levels,max_shared,max_blue_degree")
	for r := 3; r <= 6; r++ {
		for e := r - 1; e <= 6; e++ {
			if r == 6 && e == 6 || !*large && (r >= 6 || r == 5 && e > 4) {
				continue
			}
			z := search(r, e)
			fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d\n", r, e, 2*e+1, z.cores, z.placements, z.short, z.long, z.maxH, z.maxD)
		}
	}
}
