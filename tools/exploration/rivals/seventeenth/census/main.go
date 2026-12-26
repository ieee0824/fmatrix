// Command census enumerates unlabelled unicyclic graphs, then every
// occupied set. It does not import the forest frontier, the cycle DP,
// or any of their lemmas. Distances in the final test use legal moves.
package main

import (
	"flag"
	"fmt"
	"math/bits"
	"slices"
	"strings"
)

const maxN = 15

// A tree is a root followed by a sorted multiset of rooted trees.
// Each vertex emits an opening parenthesis and a closing parenthesis.
type tree struct {
	n    int
	word string
}

func trees(max int) []tree {
	var pool []tree
	for n := 1; n <= max; n++ {
		prev := len(pool)
		var visit func(int, int, string)
		visit = func(left, start int, s string) {
			if left == 0 {
				pool = append(pool, tree{n, "(" + s + ")"})
				return
			}
			for i := start; i < prev && pool[i].n <= left; i++ {
				visit(left-pool[i].n, i, s+pool[i].word)
			}
		}
		visit(n-1, 0, "")
	}
	return pool
}

// Keep exactly the least word in the orbit of the dihedral group.
// Equal rotations represent the same sequence, generated only once.
func representative(a []int) bool {
	l := len(a)
	for r, x := range a {
		if x != a[0] {
			continue
		}
		for _, step := range []int{1, -1} {
			for j := 1; j < l; j++ {
				y := a[(l+r+j*step)%l]
				if y != a[j] {
					if y < a[j] {
						return false
					}
					break
				}
			}
		}
	}
	return true
}

func necklaces(n int, yield func(string)) {
	pool := trees(n - 2)
	var word [maxN]int
	var walk func(int, int)
	walk = func(left, k int) {
		if left == 0 {
			if k >= 3 && representative(word[:k]) {
				var s strings.Builder
				for _, i := range word[:k] {
					s.WriteString(pool[i].word)
				}
				yield(s.String())
			}
			return
		}
		for j := word[0]; j < len(pool) && pool[j].n <= left; j++ {
			if left-pool[j].n < (2-k)*pool[word[0]].n {
				break
			}
			word[k] = j
			walk(left-pool[j].n, k+1)
		}
	}
	for i, t := range pool {
		if 3*t.n > n {
			break
		}
		word[0] = i
		walk(n-t.n, 1)
	}
}

type graph struct {
	n      int
	adj    [maxN]int
	root   [maxN]int
	length int
}

func decode(s string) graph {
	var g graph
	var stack [maxN]int
	link := func(i, j int) { g.adj[i] |= 1 << j; g.adj[j] |= 1 << i }
	h := 0
	for _, c := range s {
		if c == ')' {
			h--
			continue
		}
		v := g.n
		g.n++
		if h != 0 {
			link(v, stack[h-1])
		} else {
			g.root[g.length] = v
			g.length++
		}
		stack[h] = v
		h++
	}
	for i, v := range g.root[:g.length] {
		link(v, g.root[(i+1)%g.length])
	}
	return g
}

// Color inside-out, retaining sorted colored children, then minimize
// the colored cycle over both orientations and all starting roots.
func colored(word string, set int) string {
	pos, j := 0, 0
	var parse func() string
	parse = func() string {
		c := "B"
		if set>>j&1 != 0 {
			c = "R"
		}
		pos++
		j++
		var sub []string
		for word[pos] == '(' {
			sub = append(sub, parse())
		}
		pos++
		slices.Sort(sub)
		return c + strings.Join(sub, "") + "."
	}
	var a []string
	for pos < len(word) {
		a = append(a, parse())
	}
	best := ""
	l := len(a)
	for i := range a {
		for _, step := range []int{1, -1} {
			s := ""
			for j := range a {
				s += a[(i+l+j*step)%l]
			}
			if best == "" || s < best {
				best = s
			}
		}
	}
	return best
}

// Any 1-Lipschitz vertex function changes the occupied sum by at most
// one per move. Compare each initial sum to the r highest and lowest
// possible values. This only rejects configurations with witnesses.
type strip struct {
	v      [maxN]int
	lo, hi int
}

func bounds(g *graph, r, limit int, buf []strip) ([]strip, bool) {
	buf = buf[:0]
	for start := range g.n {
		var s strip
		reached := 1 << start
		layer := reached
		for d := 0; layer != 0; d++ {
			next := 0
			for rest := layer; rest != 0; rest &= rest - 1 {
				i := bits.TrailingZeros(uint(rest))
				s.v[i] = d
				next |= g.adj[i]
			}
			layer = next &^ reached
			reached |= next
		}
		if reached != 1<<g.n-1 {
			panic("disconnected graph")
		}
		tmp := s.v
		slices.Sort(tmp[:g.n])
		s.lo, s.hi = -limit, limit
		for j := range r {
			s.lo += tmp[g.n-1-j]
			s.hi += tmp[j]
		}
		if s.lo > s.hi {
			return buf, false
		}
		buf = append(buf, s)
	}
	slices.SortFunc(buf, func(a, b strip) int { return (a.hi - a.lo) - (b.hi - b.lo) })
	return buf, true
}

func admitted(strips []strip, mask int) bool {
	for i := range strips {
		s := &strips[i]
		sum := 0
		for rest := mask; rest != 0; rest &= rest - 1 {
			sum += s.v[bits.TrailingZeros(uint(rest))]
		}
		if sum < s.lo || sum > s.hi {
			return false
		}
	}
	return true
}

type solver struct {
	queue []int
	seen  []uint64
	calls uint64
}

// Breadth-first search through sets of occupied vertices. Stop the
// first time the next frontier would exceed 'limit'.
func (s *solver) test(g *graph, mask, limit int) int {
	s.calls++
	q := s.queue[:1]
	q[0] = mask
	s.seen[mask] = s.calls
	i := 0
	for d := 0; ; d++ {
		end := len(q)
		for ; i < end; i++ {
			v := q[i]
			for red := v; red != 0; red &= red - 1 {
				a := bits.TrailingZeros(uint(red))
				for to := g.adj[a] &^ v; to != 0; to &= to - 1 {
					next := v ^ (1 << a) ^ (to & -to)
					if s.seen[next] != s.calls {
						if d == limit {
							return -1
						}
						s.seen[next] = s.calls
						q = append(q, next)
					}
				}
			}
		}
		if len(q) == end {
			if end != len(s.queue) {
				panic("unreachable state")
			}
			return d
		}
	}
}

type record struct {
	r, n, limit, graphs int
	starts, bfs         uint64
	winners             map[string]int
}

func census(r int, raw bool) record {
	n := 3 * r
	c := record{r: r, n: n, limit: 2*r - 2, winners: make(map[string]int)}
	var masks []int
	for m := 0; m < 1<<n; m++ {
		if bits.OnesCount(uint(m)) == r {
			masks = append(masks, m)
		}
	}
	s := solver{queue: make([]int, len(masks)), seen: make([]uint64, 1<<n)}
	buf := make([]strip, 0, n)
	necklaces(n, func(word string) {
		c.graphs++
		c.starts += uint64(len(masks))
		g := decode(word)
		if g.n != n || g.length < 3 {
			panic("bad cycle")
		}
		if !raw {
			var ok bool
			buf, ok = bounds(&g, r, c.limit, buf)
			if !ok {
				return
			}
		}
		for _, mask := range masks {
			if !admitted(buf, mask) {
				continue
			}
			if d := s.test(&g, mask, c.limit); d >= 0 {
				w := colored(word, mask)
				if old, ok := c.winners[w]; ok && old != d {
					panic("coloring inconsistency")
				}
				c.winners[w] = d
			}
		}
	})
	c.bfs = s.calls
	return c
}

func main() {
	hi := flag.Int("hi", 3, "largest number of tokens, between 3 and 5")
	raw := flag.Bool("raw", false, "disable the distance-to-vertex filter")
	flag.Parse()
	if *hi < 3 || *hi > 5 {
		panic("available r: 3 to 5")
	}
	fmt.Println("r,n,limit,uncolored,starts,bfs,classes,steps,cycle")
	for r := 3; r <= *hi; r++ {
		c := census(r, *raw)
		var keys []string
		for k := range c.winners {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		fmtRecord := func(steps int, cycle string) {
			fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%s\n", r, c.n, c.limit, c.graphs, c.starts, c.bfs, len(keys), steps, cycle)
		}
		if len(keys) == 0 {
			fmtRecord(-1, "-")
		}
		for _, k := range keys {
			fmtRecord(c.winners[k], k)
		}
	}
}
