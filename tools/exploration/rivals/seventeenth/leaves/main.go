// Exhaust the small leaf models, retaining multiplicities but never
// requiring a file of unlabelled graphs or a canonical-labelling library.
package main

import (
	"flag"
	"fmt"
	"math/bits"
	"slices"
)

type height struct {
	value     [16]int
	root      [16]int
	sum, peak int
}
type model struct {
	g          graph
	degree     []int
	twice, far int
	labels     []height
}

func (g graph) prepare() *model {
	n := len(g)
	h := &model{g: g, degree: make([]int, n)}
	for i, v := range g {
		h.degree[i] = bits.OnesCount(uint(v))
		h.twice += h.degree[i]
		near := v | 1<<i
		for x := v; x != 0; x &= x - 1 {
			near |= g[bits.TrailingZeros(uint(x))]
		}
		h.far = max(h.far, n-bits.OnesCount(uint(near)))
	}
	// Order the variables by BFS so each new vertex has a labelled
	// neighbour. Its potential can differ from that neighbour by <=1.
	order := []int{0}
	visited := 1
	parent := make([]int, n)
	for j := 0; j < len(order); j++ {
		v := order[j]
		for x := g[v] &^ visited; x != 0; x &= x - 1 {
			i := bits.TrailingZeros(uint(x))
			order = append(order, i)
			parent[i] = v
			visited |= 1 << i
		}
	}
	if len(order) < n {
		return nil
	}
	var p [16]int
	var extend func(int, int)
	extend = func(j, fixed int) {
		if j == n {
			var row height
			lo := slices.Min(p[:n])
			for i := range n {
				v := p[i] - lo
				row.value[i] = v
				row.root[v]++
				row.sum += v
				row.peak = max(row.peak, v)
			}
			h.labels = append(h.labels, row)
			return
		}
		v := order[j]
		lo, hi := p[parent[v]]-1, p[parent[v]]+1
		for x := g[v] & fixed; x != 0; x &= x - 1 {
			w := p[bits.TrailingZeros(uint(x))]
			lo, hi = max(lo, w-1), min(hi, w+1)
		}
		for a := lo; a <= hi; a++ {
			p[v] = a
			extend(j+1, fixed|1<<v)
		}
	}
	extend(1, 1)
	return h
}

// Direct optimisation of the transport dual, with no diameter assumption.
func (h *model) radius(s []int) int {
	best := 0
	for _, p := range h.labels {
		counts := p.root
		for i, m := range s {
			counts[p.value[i]+1] += m
		}
		value, left := -p.sum, len(s)
		for level := p.peak + 1; level >= 0 && left > 0; level-- {
			take := min(left, counts[level])
			value += level * take
			left -= take
		}
		best = max(best, value)
	}
	return best
}

// Independent evaluation of (1) in LEAVES.md by closed neighbourhoods.
func (h *model) closed(s []int) int {
	n := len(s)
	var largest [16]int
	for j := range s {
		i := j
		for i > 0 && s[largest[i-1]] < s[j] {
			largest[i] = largest[i-1]
			i--
		}
		largest[i] = j
	}
	best := 0
	for set := range 1 << n {
		near, weight := set, 0
		for x := set; x != 0; x &= x - 1 {
			i := bits.TrailingZeros(uint(x))
			near |= h.g[i]
			weight += s[i]
		}
		c := bits.OnesCount(uint(set))
		needed := n - c
		for x := near; x != 0; x &= x - 1 {
			needed -= s[bits.TrailingZeros(uint(x))]
		}
		count := 0
		for _, j := range largest[:n] {
			if needed <= 0 {
				break
			}
			if near>>j&1 == 0 {
				count++
				needed -= s[j]
			}
		}
		if needed > 0 {
			panic("not enough leaves")
		}
		best = max(best, 2*n+min(n, weight)-c-bits.OnesCount(uint(near))-count)
	}
	return best
}

func (h *model) checkCounts(full bool) (tested, over int) {
	n := len(h.g)
	s := make([]int, n)
	var walk func(int, int)
	walk = func(i, m int) {
		if !full && (m > h.twice+1 || m+(n-i)*(n-1) < h.twice-1) {
			return
		}
		if i < n {
			for a := range n {
				s[i] = a
				walk(i+1, m+a)
			}
			return
		}
		if m < n {
			return
		}
		tested++
		d := h.radius(s)
		if h.far == 0 && d != h.closed(s) {
			panic(fmt.Sprint("distance mismatch ", h.g, s, d, h.closed(s)))
		}
		if d > 2*n-2 {
			return
		}
		if m > h.twice && h.far <= 4 {
			panic(fmt.Sprint("far bound ", h.g, s))
		}
		high := false
		for j := range s {
			high = high || s[j] > h.degree[j]
		}
		if m >= h.twice-1 && high {
			if h.far == 0 {
				panic(fmt.Sprint("equality condition ", h.g, s))
			}
			if over == 0 {
				fmt.Printf("outside restricted model H=%v leaves=%v D=%d\n", h.g, s, d)
			}
			over++
		}
	}
	walk(0, 0)
	return
}

func exhaustive(n int) {
	// Allowed bit z means delete one leaf of root z. Bit n is even.
	allowed := map[int]int{}
	classified(n, func(g graph, z int) {
		relabel(g, func(code int, p []int) {
			label := n
			if z < n {
				label = p[z]
			}
			allowed[code] |= 1 << label
		})
	})
	seen := make([]bool, 1<<(n*(n-1)/2))
	connected, classifiedCount, checked, over := 0, 0, 0, 0
	for code := range seen {
		if seen[code] || bits.OnesCount(uint(code)) < n-1 {
			continue
		}
		g := decode(n, code)
		relabel(g, func(mask int, _ []int) { seen[mask] = true })
		h := g.prepare()
		if h == nil {
			continue
		}
		connected++
		if n <= 6 {
			k, o := h.checkCounts(n <= 5)
			checked += k
			over += o
		}
		for z := 0; z <= n; z++ {
			if z < n && h.twice-1 < n {
				continue
			}
			s := slices.Clone(h.degree)
			if z < n {
				s[z]--
			}
			d := h.radius(s)
			if h.far == 0 && d != h.closed(s) {
				panic("boundary distance")
			}
			if (d <= 2*n-2) != (allowed[code]>>z&1 == 1) {
				panic(fmt.Sprint("family mismatch: ", g, s, d, " z=", z, " listed=", allowed[code]))
			}
			classifiedCount++
		}
	}
	if connected != []int{0, 0, 1, 2, 6, 21, 112, 853}[n] {
		panic("missing graph")
	}
	fmt.Printf("r=%d connected=%d boundary=%d distributions=%d outside=%d\n", n, connected, classifiedCount, checked, over)
}

func main() {
	limit := flag.Int("max", 7, "all unlabelled root graphs through this order (2..7)")
	flag.Parse()
	if *limit < 2 || *limit > 7 {
		panic("range")
	}
	for n := 2; n <= *limit; n++ {
		exhaustive(n)
	}
	// Also exercise the sporadic graphs and longer named families.
	extras := 0
	for n := 8; n <= 11; n++ {
		classified(n, func(g graph, z int) {
			h := g.prepare()
			s := slices.Clone(h.degree)
			if z < n {
				s[z]--
			}
			if d := h.closed(s); h.far != 0 || d > 2*n-2 || d != h.radius(s) {
				panic(fmt.Sprint("construction ", g, z, d))
			}
			extras++
		})
	}
	fmt.Println("larger labelled constructions", extras)
}
