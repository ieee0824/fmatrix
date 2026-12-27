// Package levels studies worst distances from one initial r-subset.
// Vertices 0..r-1 are initially occupied. Edges are undirected with unit
// length. Only the distances from those r roots are needed.
package levels

import (
	"errors"
	"math/bits"
	"slices"
)

var (
	ErrGraph    = errors.New("expected a connected loop-free graph and a nonempty root set")
	ErrBudget   = errors.New("state count exceeds the supplied limit")
	ErrBlueEdge = errors.New("the subset algorithm requires independent nonroots")
)

type Graph struct {
	adj, dist [][]int
	diameter  int // maximum distance between two roots, in the whole graph
}

type Result struct {
	Depth, Span        int
	Exact              bool
	Potentials, Target []int
}

// New numbers the occupied vertices first. Edges may occur more than once.
func New(n, r int, edges [][2]int) (*Graph, error) {
	if r < 1 || r > n {
		return nil, ErrGraph
	}
	g := &Graph{adj: make([][]int, n), dist: make([][]int, r)}
	for _, e := range edges {
		i, j := e[0], e[1]
		if i < 0 || j < 0 || i >= n || j >= n || i == j {
			return nil, ErrGraph
		}
		g.adj[i] = append(g.adj[i], j)
		g.adj[j] = append(g.adj[j], i)
	}
	queue := make([]int, 0, n)
	for root := range g.dist {
		d := make([]int, n)
		for i := range d {
			d[i] = -1
		}
		d[root] = 0
		queue = append(queue[:0], root)
		for k := 0; k < len(queue); k++ {
			i := queue[k]
			for _, j := range g.adj[i] {
				if d[j] >= 0 {
					continue
				}
				d[j] = d[i] + 1
				queue = append(queue, j)
			}
		}
		if len(queue) != n {
			return nil, ErrGraph
		}
		g.dist[root] = d
		g.diameter = max(g.diameter, slices.Max(d[:r]))
	}
	return g, nil
}

func stateCount(width, r, limit int) (int, error) {
	n := 1
	for range r {
		if n > limit/width {
			return 0, ErrBudget
		}
		n *= width
	}
	return n, nil
}

// Ascending zeta transform of a product of r chains, least significant
// coordinate first. For a binary chain this is the subset sum transform.
func cumulative(hist []int, width int) {
	if width == 1 {
		return
	}
	for stride := 1; stride < len(hist); stride *= width {
		for start := 0; start < len(hist); start += width * stride {
			for j := start + stride; j < start+width*stride; j++ {
				hist[j] += hist[j-stride]
			}
		}
	}
}

func (g *Graph) result(score, h int, p []int) Result {
	r, n := len(p), len(g.adj)
	counts := make([]int, n+h)
	u := make([]int, n)
	for v := range g.adj {
		d := n + h
		for i, x := range p {
			d = min(d, x+g.dist[i][v])
		}
		if v < r && d != p[v] {
			panic("a maximizing height was not feasible")
		}
		u[v] = d
		counts[d]++
	}
	// A deterministic target, with ties decided by vertex number.
	bound, remaining := len(counts)-1, r
	for counts[bound] < remaining {
		remaining -= counts[bound]
		bound--
	}
	target := make([]int, 0, r)
	got := 0
	for _, x := range p {
		got -= x
	}
	for v, d := range u {
		if d == bound && remaining > 0 {
			remaining--
		} else if d <= bound {
			continue
		}
		target = append(target, v)
		got += d
	}
	if got != score || len(target) != r {
		panic("score mismatch")
	}
	return Result{score, h, h >= g.diameter, p, target}
}

// Levels computes the exact maximum when maxSpan is negative or at
// least the root diameter. Otherwise it gives a certified lower bound.
// limit caps the number of height vectors, not the number of bytes.
func (g *Graph) Levels(maxSpan, limit int) (Result, error) {
	r := len(g.dist)
	h := g.diameter
	if maxSpan >= 0 {
		h = min(h, maxSpan)
	}
	count, err := stateCount(h+1, r, limit)
	if err != nil {
		return Result{}, err
	}
	base, hist := g.events(h, count, func(v, t int) int {
		key := 0
		for i := r - 1; i >= 0; i-- {
			key = key*(h+1) + max(0, t-g.dist[i][v])
		}
		return key
	})
	for _, line := range hist {
		cumulative(line, h+1)
	}
	best, id := -1, 0
	for j := range count {
		score := base + hist[h][j]
		for _, line := range hist[:h] {
			score += min(r, line[j])
		}
		for v := j; v != 0; v /= h + 1 {
			score -= v % (h + 1)
		}
		if score > best {
			best, id = score, j
		}
	}
	p := make([]int, r)
	for i := range p {
		p[i] = id % (h + 1)
		id /= h + 1
	}
	return g.result(best, h, p), nil
}

// In both height transforms the all-zero height vector has index 0.
// Return a negative id to discard events impossible on the selected grid.
func (g *Graph) events(h, count int, encode func(v, t int) int) (int, [][]int) {
	n, r := len(g.adj), len(g.dist)
	d := make([]int, n)
	ranks := make([]int, n)
	for v := range d {
		d[v] = n
		for _, row := range g.dist {
			d[v] = min(d[v], row[v])
		}
		ranks[d[v]]++
	}
	// delta is the r-th largest unshifted distance.
	delta, remain := n-1, r
	for ranks[delta] < remain {
		remain -= ranks[delta]
		delta--
	}
	// Keep h clipped levels, and pool everything above them in one
	// linear tail. Each vertex issues at most h dominance queries.
	hist := make([][]int, h+1)
	for i := range hist {
		hist[i] = make([]int, count)
	}
	for v, low := range d {
		for s := 1; s <= min(h, low-delta); s++ {
			hist[s-1][0]++
		}
		hist[h][0] += max(0, low-delta-h)
		for t := max(delta, low) + 1; t <= low+h; t++ {
			if key := encode(v, t); key >= 0 {
				hist[min(h, t-delta-1)][key]++
			}
		}
	}
	return r * delta, hist
}

// Independent uses a maximum over subsets for each possible number
// of zero roots. A blue vertex may have many red neighbours. The
// result is exact for root diameter <= 2 and a lower bound otherwise.
func (g *Graph) Independent(limit int) (Result, error) {
	r, n := len(g.dist), len(g.adj)
	states, err := stateCount(2, r, limit)
	if err != nil {
		return Result{}, err
	}
	full := states - 1
	classes := make([]int, states)
	block := make([]int, r)
	for i, x := range g.adj {
		mask := 0
		for _, j := range x {
			if j >= r {
				if i >= r {
					return Result{}, ErrBlueEdge
				}
				continue
			}
			mask |= 1 << j
		}
		if i < r {
			block[i] = mask | 1<<i
		} else {
			classes[mask]++
		}
	}
	cumulative(classes, 2)
	available := make([]int, states)
	available[0] = full
	for i := 1; i < states; i++ {
		available[i] = available[i&(i-1)] &^ block[bits.TrailingZeros(uint(i))]
	}
	best, top, bottom := -1, 0, 0
	arg := make([]int, states)
	for k := 0; k <= r; k++ {
		for i := range states {
			if bits.OnesCount(uint(i)) == k {
				arg[i] = i
			} else {
				arg[i] = -1
			}
		}
		// arg[S] maximizes classes[full minus A] over k-sets A in S.
		for bit := 1; bit < states; bit *= 2 {
			for i := range states {
				if i&bit == 0 {
					continue
				}
				a, b := arg[i], arg[i^bit]
				if b >= 0 && (a < 0 || classes[full^b] > classes[full^a]) {
					arg[i] = b
				}
			}
		}
		for i, allow := range available {
			a := arg[allow]
			if a < 0 {
				continue
			}
			score := min(n-r, k) + min(r-bits.OnesCount(uint(i)), classes[full^a]) + min(r, classes[i])
			if score > best {
				best, top, bottom = score, i, a
			}
		}
	}
	p := make([]int, r)
	for i := range p {
		p[i] = 1 + (top >> i & 1) - (bottom >> i & 1)
	}
	// Global translations leave the score invariant.
	low := slices.Min(p)
	for i := range p {
		p[i] -= low
	}
	return g.result(best, min(g.diameter, 2), p), nil
}
