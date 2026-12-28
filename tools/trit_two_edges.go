//go:build ignore

// Finite parts of docs/TRIT_TWO_EDGES.md.
// GOMAXPROCS=1 go run -p 1 tools/trit_two_edges.go
package main

import (
	"fmt"
	"math/bits"
	"sort"
)

type vec [5]int
type set [4]uint64

func (s set) count() int {
	return bits.OnesCount64(s[0]) + bits.OnesCount64(s[1]) + bits.OnesCount64(s[2]) + bits.OnesCount64(s[3])
}
func (s set) and(t set) set { return set{s[0] & t[0], s[1] & t[1], s[2] & t[2], s[3] & t[3]} }
func low(a int) int         { return (a | 256) & -(a | 256) } // gcd(a,256)
func gcd(v vec) int         { return low(v[0] | v[1] | v[2] | v[3] | v[4]) }

// For a shift u, a start q fails on this axis if m*q+x is in [256-u,255] mod 256.
func bad(m, u, x int) (b set) {
	for q := 0; q < 256; q++ {
		if (m*q+x)&255 >= 256-u {
			b[q>>6] |= 1 << uint(q&63)
		}
	}
	return
}

// Minimum number of starts failing on both axes. Phases within one low(m)-sized
// block give the same mask. In an unrestricted orbit we can translate q to fix
// the first block at zero. Anchored phases must each allow three steps.
func overlap(a, b, u, v int, anchor bool) int {
	if u == 0 || v == 0 {
		return 0
	}
	if u%low(a) != 0 || v%low(b) != 0 {
		panic("width")
	}
	lim1, lim2 := 1, 256
	if anchor {
		lim1, lim2 = 256-3*u, 256-3*v
	}
	var masks [256]set
	for y := 0; y < lim2; y += low(b) {
		masks[y] = bad(b, v, y)
	}
	best := 256
	for x := 0; x < lim1 && best > 0; x += low(a) {
		f := bad(a, u, x)
		for y := 0; y < lim2; y += low(b) {
			best = min(best, f.and(masks[y]).count())
		}
	}
	return best
}

var cache = make(map[uint32]int)

func anchoredPair(a, b, x, y int) int {
	key := uint32(a)<<24 | uint32(b)<<16 | uint32(x)<<8 | uint32(y)
	if v, ok := cache[key]; ok {
		return v
	}
	v := overlap(a, b, x, y, true)
	cache[key] = v
	return v
}

type proof struct {
	limit, maxSum, need                           int
	base, fixed                                   [86][86]int
	candidates, odd, lifted, slopes, split, nodes int
}

// Upper bound on the union by subtracting intersections on a spanning tree.
// Stage 1 uses the orbit average. Stage 2 knows all five multipliers.
func (p *proof) enough(u vec, sum, g int, m *vec) bool {
	var w [5]int
	used, i := 1, 0
	for z := 1; z < 5; z++ {
		cost, next := -1, 0
		for j := 0; j < 5; j++ {
			if used>>j&1 != 0 {
				continue
			}
			a, b := u[i], u[j]
			var v int
			if m == nil {
				v = ((g-1)*p.base[a][b] + p.fixed[a][b]) / g
			} else {
				v = anchoredPair(m[i], m[j], a, b)
			}
			w[j] = max(w[j], v)
			if w[j] > cost {
				cost, next = w[j], j
			}
		}
		sum -= cost
		if 256-sum >= p.need {
			return true
		}
		used |= 1 << next
		i = next
	}
	return false
}

func (p *proof) visit(u vec, count, sum int) {
	if count < 5 {
		hi := p.limit
		if count > 0 {
			hi = u[count-1]
		}
		for a := min(hi, p.maxSum-sum); a >= 0 && sum+(5-count)*a > 256-p.need; a-- {
			u[count] = a
			p.visit(u, count+1, sum+a)
		}
		return
	}
	p.candidates++
	g := gcd(u)
	odd, ref := 0, 0
	for i, a := range u {
		if a/g&1 != 0 {
			odd++
			ref = i
		}
	}
	if odd < 3 {
		return
	}
	p.odd++
	if p.enough(u, sum, g, nil) {
		return
	}
	p.lifted++

	// Rename q so the displacement is g and one odd coefficient is u[ref]/g.
	// Equal widths outside ref can be permuted. A zero width never wraps.
	var m vec
	var list func(int)
	list = func(i int) {
		if i == 5 {
			p.slopes++
			if g > 1 && p.enough(u, sum, g, &m) {
				return
			}
			p.split++
			var boxes [5]*block
			for j := range boxes {
				boxes[j] = interval(u[j], m[j])
			}
			if !p.all(boxes) {
				panic(fmt.Sprintf("unresolved widths %v slopes %v", u, m))
			}
			return
		}
		for r := 0; r < g; r++ {
			if (i == ref || u[i] == 0) && r > 0 {
				break
			}
			m[i] = u[i]/g + r*(256/g)
			if i > 0 && i != ref && u[i] == u[i-1] && m[i-1] > m[i] {
				continue
			}
			list(i + 1)
		}
	}
	list(0)
}

// A node holds the starts that work for every phase in this interval.
type block struct {
	mask        set
	left, right *block
}

var pool [86][256]*block

func interval(w, m int) *block {
	if b := pool[w][m]; b != nil {
		return b
	}
	step := low(m)
	if w%step != 0 {
		panic("phase block")
	}
	var build func(int, int) *block
	build = func(lo, hi int) *block {
		if hi-lo == 1 {
			v := bad(m, w, lo*step)
			return &block{mask: set{^v[0], ^v[1], ^v[2], ^v[3]}}
		}
		mid := (lo + hi) / 2
		left, right := build(lo, mid), build(mid, hi)
		return &block{left.mask.and(right.mask), left, right}
	}
	b := build(0, (256-3*w)/step)
	pool[w][m] = b
	return b
}

func (p *proof) all(b [5]*block) bool {
	p.nodes++
	mask := b[0].mask.and(b[1].mask).and(b[2].mask).and(b[3].mask).and(b[4].mask)
	if mask.count() >= p.need {
		return true
	}
	// Splitting the most restrictive axis first is just an ordering choice.
	i, h := -1, 257
	for j, v := range b {
		if v.left != nil && v.mask.count() < h {
			h = v.mask.count()
			i = j
		}
	}
	if i < 0 {
		return false
	}
	v := b[i]
	b[i] = v.left
	if !p.all(b) {
		return false
	}
	b[i] = v.right
	return p.all(b)
}

func run(limit, sum, need int) {
	p := proof{limit: limit, maxSum: sum, need: need}
	for a := 1; a <= limit; a++ {
		for b := 1; b <= a; b++ {
			s, t := overlap(a, b, a, b, false), overlap(a, b, a, b, true)
			p.base[a][b], p.base[b][a] = s, s
			p.fixed[a][b], p.fixed[b][a] = t, t
		}
	}
	p.visit(vec{}, 0, 0)
	fmt.Printf("max=%d sum<=%d need=%d: widths=%d odd=%d to_lift=%d slopes=%d to_split=%d boxes=%d\n",
		limit, sum, need, p.candidates, p.odd, p.lifted, p.slopes, p.split, p.nodes)
}

// Count disjoint subset pairs for a down-closed family on the smaller side.
// Choose the other side by taking the highest available degrees.
func maximum(a, b int) int {
	best := 0
	var search func(uint32, int, int)
	search = func(mask uint32, k, first int) {
		if k == a {
			var degrees [32]int
			for j := 0; j < 32; j++ {
				for i := 0; i < 32; i++ {
					if mask>>i&1 != 0 && i&j == 0 {
						degrees[j]++
					}
				}
			}
			sort.Ints(degrees[:])
			n := 0
			for _, d := range degrees[32-b:] {
				n += d
			}
			best = max(best, n)
			return
		}
		for i := first; i < 32; i++ {
			ok := true
			for z := i; z != 0; z &= z - 1 {
				if mask>>(i^(z&-z))&1 == 0 {
					ok = false
					break
				}
			}
			if ok {
				search(mask|1<<i, k+1, i+1)
			}
		}
	}
	search(1, 1, 1)
	return best
}

// Here q -> q+1 traverses all points. Its final step wraps, so a run cannot
// cross the cut. A path of l points needs floor(2*l/3) holes.
func example() {
	u, x := vec{57, 57, 64, 71, 85}, vec{0, 84, 0, 13, 0}
	edges, removed, run := 0, 0, 0
	for q := 0; q < 256; q++ {
		ok := true
		for i, a := range u {
			if ((a*q+x[i])&255)+a > 255 {
				ok = false
			}
		}
		if ok {
			edges++
			run++
		} else {
			removed += 2 * (1 + run) / 3
			run = 0
		}
	}
	if run != 0 || edges != 17 || removed != 16 {
		panic("line regression")
	}
	fmt.Printf("example: starts=%d minimum_holes=%d\n", edges, removed)
}

func main() {
	run(63, 315, 27)
	run(85, 283, 20)
	for a := 1; a <= 6; a++ {
		v := maximum(a, 13-a)
		if v > 36 {
			panic("disjointness bound")
		}
		fmt.Printf("parts=%d,%d edges<=%d\n", a, 13-a, v)
	}
	example()
}
