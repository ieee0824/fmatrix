// Exhaustive feasibility for one-cycle graphs. A red vertex is initially
// occupied. The target is any set of r vertices, regardless of colour.
package main

import (
	"flag"
	"fmt"
)

type key struct{ red, blue int }

func (k key) size() int     { return k.red + k.blue }
func (k key) sub(j key) key { return key{k.red - j.red, k.blue - j.blue} }

func abs(i int) int {
	if i < 0 {
		return -i
	}
	return i
}

// f[k] is the worst internal cost at k targets. how encodes a witness
// in preorder, R or B for a vertex followed by its children and a dot.
type branch struct {
	f   []int
	how string
}

func leq(x, y []int) bool {
	for i, v := range x {
		if v > y[i] {
			return false
		}
	}
	return true
}

type problem struct {
	target                key
	threshold             int
	tried, cut, discarded int
	forests, blocks       map[key][]branch
	// Cells are final before they can be used in any later transition.
	paths map[key][]path
}

// Every target count under consideration has room in the complement.
// For that complement, choose as many blue targets as possible. A gained
// point needs a distinct incoming edge and a lost one a distinct outgoing
// edge. For a forest the edge to its common parent is already counted,
// so one outside vertex (the parent) may be covered for free.
func (p *problem) feasible(k key, v []int, allowance int) bool {
	rem := p.target.sub(k)
	for t := max(0, p.target.red-rem.size()); t < len(v); t++ {
		outside := p.target.red - t
		gained := min(outside, rem.blue)
		lost := rem.red - outside + gained
		if v[t]+max(0, max(gained, lost)-allowance) > p.threshold {
			return false
		}
	}
	return true
}

// Keep only the pointwise minimal vectors in one size and colour cell.
func (p *problem) keep(bank map[key][]branch, k key, v branch, allowance int) {
	if !p.feasible(k, v.f, allowance) {
		return
	}
	cell := bank[k]
	for _, old := range cell {
		if leq(old.f, v.f) {
			return
		}
	}
	dst := cell[:0]
	for _, old := range cell {
		if !leq(v.f, old.f) {
			dst = append(dst, old)
		}
	}
	bank[k] = append(dst, v)
}

// A cycle vertex with its rooted forest is a block. Adding an edge from
// that vertex to a parent also makes a one-component forest.
func (p *problem) prepare(k key) {
	limit := min(p.target.red, k.size())
	for colour := 0; colour <= 1; colour++ {
		below := k.sub(key{colour, 1 - colour})
		for _, a := range p.forests[below] {
			f := make([]int, limit+1)
			for i := range f {
				if i < len(a.f) {
					f[i] = a.f[i]
				}
				if i > 0 {
					f[i] = max(f[i], a.f[i-1])
				}
			}
			how := "B" + a.how + "."
			if colour == 1 {
				how = "R" + a.how + "."
			}
			p.keep(p.blocks, k, branch{f, how}, 0)
			g := make([]int, len(f))
			for i, x := range f {
				g[i] = x + abs(i-k.red)
			}
			p.keep(p.forests, k, branch{g, how}, 1)
		}
	}
	// Max-plus convolution adds disjoint forests. Avoid mirrored splits.
	for left := 1; left <= k.size()/2; left++ {
		for a := max(0, left-k.blue); a <= min(left, k.red); a++ {
			u := key{a, left - a}
			v := k.sub(u)
			if u.size() == v.size() && u.red > v.red {
				continue
			}
			for _, x := range p.forests[u] {
				for _, y := range p.forests[v] {
					z := make([]int, limit+1)
					for i, c := range x.f {
						for j, d := range y.f[:min(len(y.f), len(z)-i)] {
							z[i+j] = max(z[i+j], c+d)
						}
					}
					p.keep(p.forests, k, branch{z, x.how + y.how}, 1)
				}
			}
		}
	}
}

// A path starts at height zero. For a fixed end height h and target
// count t the DP keeps max sum_i [f_i(t_i)+h_i*(t_i-red_i)] subject
// to |h_i-h_(i-1)| <= 1. Closing the cycle means |h| <= 1.
type path struct {
	// h = 0, -1, +1, -2, +2, ...
	scores          [][]int
	length, largest int
	how             string
}

func height(i int) int {
	if i%2 == 0 {
		return i / 2
	}
	return -(i + 1) / 2
}
func idx(h int) int {
	if h >= 0 {
		return h * 2
	}
	return -h*2 - 1
}

// Rotate a valid cycle to begin at its largest block. Replacement must
// permit every later block size and have enough vertices for a true
// cycle. Missing potential states have score minus infinity.
func dominates(a, b path) bool {
	if a.largest < b.largest || min(a.length, 3) < min(b.length, 3) || len(a.scores) > len(b.scores) {
		return false
	}
	for i, row := range a.scores {
		if !leq(row, b.scores[i]) {
			return false
		}
	}
	return true
}

func (p *problem) put(k key, x path) {
	cell := p.paths[k]
	for _, y := range cell {
		if dominates(y, x) {
			p.discarded++
			return
		}
	}
	rest := cell[:0]
	for _, y := range cell {
		if !dominates(x, y) {
			rest = append(rest, y)
		} else {
			p.discarded++
		}
	}
	p.paths[k] = append(rest, x)
}

// The outermost heights cannot return to zero if the remaining vertices
// all lie on the cycle. For h=0 the two crossing edges are uncharged.
// For h=+/-1 the crossing at the end can cover one exterior endpoint.
func (p *problem) extend(k key, x path, u key, b branch) (path, bool) {
	p.tried++
	r := p.target.red
	n := p.target.size()
	old := (len(x.scores) - 1) / 2
	// The fixed-length search can discard impossible heights early.
	// No retained predecessor can move more than one unit.
	radius := min(x.length, n-k.size()+1, old+1)
	out := path{length: x.length + 1, largest: x.largest, scores: make([][]int, 2*radius+1)}
	count := min(r, k.size()) + 1
	for hi := range out.scores {
		h := height(hi)
		f := make([]int, count)
		for i := range f {
			f[i] = -1 << 28
		}
		for i, v := range x.scores[0] {
			if abs(h) > old {
				v = x.scores[idx(max(-old, min(old, h)))][i]
			} else {
				v = x.scores[hi][i]
			}
			for j := max(-old, h-1); j <= min(old, h+1); j++ {
				v = max(v, x.scores[idx(j)][i])
			}
			for a, cost := range b.f[:min(len(b.f), count-i)] {
				f[i+a] = max(f[i+a], v+cost+h*(a-u.red))
			}
		}
		if abs(h) <= 1 && !p.feasible(k, f, abs(h)) {
			p.cut++
			return path{}, false
		}
		out.scores[hi] = f
	}
	out.how = x.how + b.how
	return out, true
}

func (p *problem) solve() (path, int) {
	p.forests = map[key][]branch{{}: {{[]int{0}, ""}}}
	p.blocks = map[key][]branch{}
	p.paths = map[key][]path{}
	n, r := p.target.size(), p.target.red
	// At least three vertices are needed on the cycle.
	for size := 1; size <= n-2; size++ {
		for a := max(0, size-p.target.blue); a <= min(size, r); a++ {
			k := key{a, size - a}
			p.prepare(k)
			for _, v := range p.blocks[k] {
				p.put(k, path{[][]int{v.f}, 1, size, v.how})
			}
		}
	}
	for size := 1; size < n; size++ {
		for a := max(0, size-p.target.blue); a <= min(size, r); a++ {
			k := key{a, size - a}
			rem := p.target.sub(k)
			for _, x := range p.paths[k] {
				for next := 1; next <= min(x.largest, rem.size()); next++ {
					if x.length == 1 && next == rem.size() {
						continue
					}
					for red := max(0, next-rem.blue); red <= min(rem.red, next); red++ {
						u := key{red, next - red}
						dst := key{a + red, size + next - a - red}
						for _, b := range p.blocks[u] {
							z, ok := p.extend(dst, x, u, b)
							if !ok {
								continue
							}
							if dst == p.target {
								d := max(z.scores[0][r], z.scores[1][r], z.scores[2][r])
								if d <= p.threshold {
									return z, d
								}
							} else {
								p.put(dst, z)
							}
						}
					}
				}
			}
			delete(p.paths, k)
		}
	}
	return path{}, -1
}

func main() {
	lo := flag.Int("lo", 3, "first occupied count")
	hi := flag.Int("hi", 7, "last occupied count")
	extra := flag.Int("extra", 0, "n = 3r + extra")
	circumference := flag.Int("length", 0, "fix the unique cycle length")
	floor := flag.Int("minimum", 0, "smallest red count searched, enables induction")
	two := flag.Bool("two", false, "test both connected n+1 edge graph types")
	flag.Parse()
	if *two {
		if *floor != 0 || *circumference != 0 {
			panic("single-cycle options not applicable")
		}
		runBicycles(*lo, *hi, *extra)
		return
	}
	if *floor != 0 && (*floor < 2 || *lo < *floor || *extra != 0 || *circumference < 3) {
		panic("bad induction domain")
	}
	for r := *lo; r <= *hi; r++ {
		p := problem{target: key{r, 2*r + *extra}, threshold: 2*r - 2}
		if r < 2 || r > 84 || p.target.blue < r || p.target.size() > 256 {
			panic("unsupported range")
		}
		var got path
		var d int
		if *circumference == 0 {
			got, d = p.solve()
		} else {
			got, d = p.limited(*circumference, *floor)
		}
		if d < 0 {
			got.how = "-"
		}
		if *circumference > 0 {
			fmt.Printf("request=%d minimum=%d ", *circumference, *floor)
		}
		fmt.Printf("r=%d n=%d threshold=%d feasible=%t steps=%d tries=%d bound=%d dominated=%d cycle=%d %s\n",
			r, p.target.size(), p.threshold, d >= 0, d, p.tried, p.cut, p.discarded, got.length, got.how)
		if *circumference == 0 && *extra == 0 && r >= 3 && r <= 5 && d < 0 {
			panic("missing cycle")
		}
	}
}
