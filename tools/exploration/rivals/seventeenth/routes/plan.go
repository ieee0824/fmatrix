// Construct shortest scans of a leaf table with root diameter at most two.
package main

import (
	"fmt"
	"math/bits"
	"slices"
)

type arc struct{ u, v byte }
type layout struct {
	r, n   int
	adj    []uint64
	leaves []int
	pair   []arc
	owner  []int
	id     [][]int
}

func bit(i int) uint64 { return uint64(1) << uint(i) }

// Use all r roots in the initial sum. A leaf has a single root
// neighbour, so the last step into a leaf is forced.
func build(kind string, r int) *layout {
	if r < 5 || r > 63 {
		panic("need 5 to 63 roots")
	}
	adj := make([]uint64, r)
	add := func(i, j int) { adj[i] |= bit(j); adj[j] |= bit(i) }
	reduce := 0
	switch kind {
	case "star", "slow", "plus":
		for j := 1; j < r; j++ {
			add(0, j)
		}
		if kind == "plus" {
			add(1, 2)
			add(1, 3)
			reduce = 1
		}
	case "cycle":
		add(0, 2)
		add(2, 3)
		add(3, 1)
		for i := 4; i < r; i++ {
			add(0, i)
			add(1, i)
		}
		reduce = 2
	case "dense":
		for i := range r {
			for j := 0; j < i; j++ {
				if i/2 != j/2 {
					add(i, j)
				}
			}
		}
	default:
		panic("unknown family")
	}
	leaves := make([]int, r)
	for i, a := range adj {
		leaves[i] = bits.OnesCount64(a)
	}
	if kind == "slow" {
		leaves[1]--
		leaves[2]--
	} else {
		leaves[reduce] -= 2
	}
	return makeLayout(adj, leaves)
}

func makeLayout(adj []uint64, leaves []int) *layout {
	r := len(adj)
	n := r
	for _, v := range leaves {
		n += v
	}
	if r < 2 || r > 63 || n > 256 || n < r {
		panic("layout size")
	}
	g := &layout{r: r, n: n, adj: adj, leaves: leaves, owner: make([]int, n), id: make([][]int, n)}
	for i := range n {
		g.id[i] = make([]int, n)
	}
	link := func(i, j int) {
		if j <= i || j >= n || g.id[i][j] != 0 {
			panic("invalid edge")
		}
		g.pair = append(g.pair, arc{byte(i), byte(j)})
		g.id[i][j] = len(g.pair)
		g.id[j][i] = -len(g.pair)
	}
	t := r
	for i, a := range adj {
		if a&bit(i) != 0 || a>>r != 0 || leaves[i] < 0 {
			panic("invalid adjacency or leaf count")
		}
		for j := 0; j < i; j++ {
			if (a&bit(j) != 0) != (adj[j]&bit(i) != 0) {
				panic("asymmetric")
			}
			if a&bit(j) != 0 {
				link(j, i)
			} else if a&adj[j] == 0 {
				panic("root distance above two")
			}
		}
		for range leaves[i] {
			link(i, t)
			g.owner[t] = i
			t++
		}
	}
	return g
}

// Common roots can stay put by the triangle inequality. Among the
// remaining sources, first match every available home root to one
// requested leaf. All subsequent costs are now 2 or 3. Maximize the
// number of cost-2 pairs by augmenting paths. No assignment matrix
// over all original columns is needed.
func (g *layout) route(target []int) []byte {
	if len(target) != g.r {
		panic("wrong weight")
	}
	selected := make([]bool, g.n)
	free := bit(g.r) - 1
	var ends []int
	for _, v := range target {
		if v < 0 || v >= g.n || selected[v] {
			panic("not a set")
		}
		selected[v] = true
		if v < g.r {
			free &^= bit(v)
		} else {
			ends = append(ends, v)
		}
	}
	// Sort once so an input permutation has an identical stream.
	slices.Sort(ends)
	from := make([]int, len(ends))
	var unmatched []int
	for i, v := range ends {
		root := g.owner[v]
		if free&bit(root) != 0 {
			free &^= bit(root)
			from[i] = root
		} else {
			unmatched = append(unmatched, i)
			from[i] = -1
		}
	}
	var seen uint64
	var augment func(int) bool
	augment = func(x int) bool {
		if seen&bit(x) != 0 {
			return false
		}
		seen |= bit(x)
		for _, i := range unmatched {
			if g.adj[x]&bit(g.owner[ends[i]]) == 0 {
				continue
			}
			if from[i] < 0 || augment(from[i]) {
				from[i] = x
				return true
			}
		}
		return false
	}
	for a := free; a != 0; a &= a - 1 {
		seen = 0
		augment(bits.TrailingZeros64(a))
	}
	for _, i := range unmatched {
		if from[i] >= 0 {
			free &^= bit(from[i])
		}
	}
	for _, i := range unmatched {
		if from[i] < 0 {
			from[i] = bits.TrailingZeros64(free)
			free &= free - 1
		}
	}
	word := g.width()
	result := make([]byte, 1, 1+3*g.r*word)
	occupied := make([]bool, g.n)
	for i := range g.r {
		occupied[i] = true
	}
	move := func(u, v int) {
		code := g.id[u][v]
		if !occupied[u] || occupied[v] || code == 0 {
			panic("illegal move")
		}
		occupied[u], occupied[v] = false, true
		sign := 0
		if code < 0 {
			code = -code
			sign = 1
		}
		code = 2*(code-1) + sign
		result = append(result, byte(code))
		if word == 2 {
			result = append(result, byte(code>>8))
		}
		result[0]++
	}
	for i, leaf := range ends {
		x, y := from[i], g.owner[leaf]
		p := [4]int{x, y, leaf}
		n := 3
		if x == y {
			p[1] = leaf
			n = 2
		} else if g.adj[x]&bit(y) == 0 {
			middle := bits.TrailingZeros64(g.adj[x] & g.adj[y])
			p = [4]int{x, middle, y, leaf}
			n = 4
		}
		// Empty a hole from the far end. After completing this path
		// every interior root has its previous occupancy again.
		for hi := n - 1; hi > 0; {
			lo := hi - 1
			for !occupied[p[lo]] {
				lo--
			}
			for j := lo; j < hi; j++ {
				move(p[j], p[j+1])
			}
			hi = lo
		}
	}
	if !slices.Equal(occupied, selected) {
		panic("wrong terminal set")
	}
	return result
}

func (g *layout) width() int {
	if len(g.pair) <= 128 {
		return 1
	}
	return 2
}

// Independent step decoder checks both signed IDs and occupancy.
func (g *layout) verify(code []byte, target []int) {
	have := make([]bool, g.n)
	for j := range g.r {
		have[j] = true
	}
	w := g.width()
	if len(code) != 1+w*int(code[0]) {
		panic("bad byte count")
	}
	for i := 1; i < len(code); i += w {
		idx := int(code[i])
		if w == 2 {
			idx += int(code[i+1]) << 8
		}
		e := g.pair[idx/2]
		a, b := e.u, e.v
		if idx%2 != 0 {
			a, b = b, a
		}
		if !have[a] || have[b] {
			panic(fmt.Sprint("bad move ", i))
		}
		have[a], have[b] = false, true
	}
	for _, v := range target {
		if !have[v] {
			panic("bad output")
		}
		have[v] = false
	}
	for _, v := range have {
		if v {
			panic("excess token")
		}
	}
}
