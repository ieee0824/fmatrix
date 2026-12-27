// Exact forest profiles for the minimum eccentricity in a tree token graph.
// Run outside the timed experiments. See SHARP.md for the proof.
package main

import (
	"flag"
	"fmt"
	"math/bits"
	"os"
	"strconv"
	"strings"
)

// entry k maximizes the number of token moves across all choices of k
// targets below a fixed parent, including flow on the edge to that parent.
type profile []int
type frontier []profile

func abs(x int) int { return max(x, -x) }

func branch(h profile, a int) profile {
	f := make(profile, len(h)+1)
	for k := range f {
		best := -1
		if k > 0 {
			best = h[k-1]
		}
		if k < len(h) {
			best = max(best, h[k])
		}
		f[k] = abs(a-k) + best
	}
	return f
}

func merge(c, f profile) profile {
	h := make(profile, len(c)+len(f)-1)
	for i, x := range c {
		for j, y := range f {
			h[i+j] = max(h[i+j], x+y)
		}
	}
	return h
}

func le(a, b profile) bool {
	for i, v := range a {
		if v > b[i] {
			return false
		}
	}
	return true
}

// Both maximizing recurrences are monotone. Keeping the coordinate-wise
// smaller alternatives preserves the minima for each target count.
func (u frontier) add(f profile) frontier {
	for _, g := range u {
		if le(g, f) {
			return u
		}
	}
	i := 0
	for _, g := range u {
		if !le(f, g) {
			u[i] = g
			i++
		}
	}
	return append(u[:i], f)
}

func sharp(a, b int) int {
	if a > b {
		a, b = b, a
	}
	if a == 0 {
		return 0
	}
	return min(2*a-1, a+(b-1)/2)
}

// Closed forms supplied independently of the profile enumerator. The
// parent can choose to take its top vertex iff the child target count is
// k-1, so the minimum of the two-way maximum is needed as well.
func predictedPair(a, b, k int) int {
	if k > b {
		a, b, k = b, a, a+b+1-k
	}
	t := max(b-a, 0)
	switch {
	case k == 0:
		return a
	case k <= t:
		if k <= a {
			return a + k - 1
		}
		return a + k
	default:
		return a + (k+t)/2
	}
}

func predictedForest(a, b, k int) int {
	if k > b {
		a, b, k = b, a, a+b-k
	}
	p := predictedPair(a, b, k)
	t := max(b-a, 0)
	if k > t && (k == a || k == b) && (k-t)%2 == 0 {
		p--
	}
	return p
}

func pairValues(v frontier, n int) profile {
	p := make(profile, n+2)
	for k := range p {
		p[k] = 1 << 30
		for _, f := range v {
			fk := 0
			if k < len(f) {
				fk = f[k]
			}
			if k != 0 {
				fk = max(fk, f[k-1])
			}
			p[k] = min(p[k], fk)
		}
	}
	return p
}

func audit(a, b int, ts, fs, ps, red, blue profile) int {
	n := a + b
	count := 0
	check := func(tag string, k, want, got int) {
		if want != got {
			panic(fmt.Sprintf("%s a=%d b=%d k=%d got %d expected %d", tag, a, b, k, got, want))
		}
		count++
	}
	for k, v := range ps {
		check("pair", k, predictedPair(a, b, k), v)
	}
	for k := 0; k <= n; k++ {
		check("forest", k, predictedForest(a, b, k), fs[k])
		best := 1 << 30
		if a > 0 {
			cost := abs(a-k) + predictedPair(a-1, b, k)
			check("red top", k, cost, red[k])
			best = min(best, cost)
		}
		if b > 0 {
			cost := abs(a-k) + predictedPair(a, b-1, k)
			check("blue top", k, cost, blue[k])
			best = min(best, cost)
		}
		check("tree", k, best, ts[k])
	}
	return count
}

func fromTop(v frontier, a int) profile {
	if len(v) == 0 {
		return nil
	}
	p := pairValues(v, len(v[0])-1)
	for k := range p {
		p[k] += abs(a - k)
	}
	return p
}

type stats struct {
	trees, forests, candidates, frontChecks, negative, tight int
}

func verify(f profile, a int, cnt *stats) {
	n := len(f) - 1
	b := n - a
	s := b - a
	bad := func(i int, why string) { panic(fmt.Sprintf("a=%d b=%d k=%d %s F=%v", a, b, i, why, f)) }
	g := func(i int) int { return 2*f[i] - n - i }
	for k, v := range f {
		if k > s && v < b {
			bad(k, "(3)")
		}
		if k <= s && v < a+k-1 {
			bad(k, "A")
		}
		if k <= s || k > b {
			continue
		}
		cnt.frontChecks++
		x := g(k)
		if x < -2 {
			bad(k, "G")
		}
		if x < 0 {
			cnt.negative++
			if k == 0 || k == n || g(k-1)+g(k+1) < 0 {
				bad(k, "neighbors")
			}
		}
		if x == -2 {
			cnt.tight++
			if g(k-1) < 1 || g(k+1) < -1 {
				bad(k, "left and right")
			}
		}
	}
}

func values(v []frontier, n, a int) profile {
	p := make(profile, n+1)
	for k := range p {
		p[k] = 1 << 30
		for _, f := range v[a] {
			p[k] = min(p[k], f[k])
		}
		if p[k] == 1<<30 {
			panic("empty frontier")
		}
	}
	return p
}

func vector(f profile) string {
	q := make([]string, len(f))
	for i, x := range f {
		q[i] = strconv.Itoa(x)
	}
	return strings.Join(q, " ")
}

// How much must be lost when one fixed forest serves all target
// counts? Dominance is safe because the per-count minimum is fixed.
func regret(v frontier, fs profile, limit int) int {
	best := 1 << 30
	for _, p := range v {
		r := 0
		for k := 0; k <= limit; k++ {
			r = max(r, p[k]-fs[k])
		}
		best = min(best, r)
	}
	return best
}

// The interval version asks for the smallest absolute cost cap shared
// between all target counts in a contiguous range.
func intervals(a, b int, v frontier) int {
	n := a + b
	count := 0
	best := make(profile, n+1)
	for lo := 0; lo <= n; lo++ {
		for k := lo; k <= n; k++ {
			best[k] = 1 << 30
		}
		for _, p := range v {
			peak := 0
			for hi := lo; hi <= n; hi++ {
				peak = max(peak, p[hi])
				best[hi] = min(best[hi], peak)
			}
		}
		for hi := lo; hi <= n; hi++ {
			var want int
			switch {
			case lo == hi:
				want = predictedForest(a, b, lo)
			case hi <= b:
				want = predictedPair(a, b, hi)
			case lo >= b:
				want = predictedPair(b, a, n-lo)
			default:
				want = n - (max(0, min(a, b)-min(b-lo, hi-b))+1)/2
			}
			if want != best[hi] {
				panic(fmt.Sprintf("interval a=%d b=%d lo=%d hi=%d expected %d got %d", a, b, lo, hi, want, best[hi]))
			}
			count++
		}
	}
	return count
}

// Intervals that strictly contain b. Subtract each individual optimum
// before taking the maximum, then choose the common forest.
func crossLosses(a, b int, v frontier, base profile) int {
	n, r := a+b, min(a, b)
	count := 0
	best := make(profile, n+1)
	for lo := 0; lo < b; lo++ {
		for k := b + 1; k <= n; k++ {
			best[k] = 1 << 30
		}
		for _, p := range v {
			peak := 0
			for hi := lo; hi <= n; hi++ {
				peak = max(peak, p[hi]-base[hi])
				if hi > b {
					best[hi] = min(best[hi], peak)
				}
			}
		}
		for hi := b + 1; hi <= n; hi++ {
			left, right := min(r, b-lo), min(r, hi-b)
			want := min(r/2+1, n-(r-left+1)/2-base[b-left], n-(r-right+1)/2-base[b+right])
			if want != best[hi] {
				panic(fmt.Sprintf("regret a=%d b=%d lo=%d hi=%d want %d got %d", a, b, lo, hi, want, best[hi]))
			}
			count++
		}
	}
	return count
}

func exact(high int, table bool) {
	trees := make([][]frontier, high+1)
	forests := make([][]frontier, high+1)
	forests[0] = []frontier{{{0}}}
	if table {
		fmt.Println("n,a,b,minimum_D,tree_by_k,forest_by_k,pair_by_k,red_by_k,blue_by_k,half_loss,all_loss")
	} else {
		fmt.Println("n,tree_profiles,forest_profiles,candidates,checked_G,negative_G,minus_two,formulas,intervals,cross_losses,tree_min_D")
	}
	for n := 1; n <= high; n++ {
		cnt := stats{}
		t, f := make([]frontier, n+1), make([]frontier, n+1)
		trees[n], forests[n] = t, f
		for prev, hs := range forests[n-1] {
			for _, h := range hs {
				for a := prev; a <= prev+1; a++ {
					t[a] = t[a].add(branch(h, a))
					cnt.candidates++
				}
			}
		}
		for size := 1; size <= n; size++ {
			for a, bs := range trees[size] {
				for _, u := range bs {
					for i, fs := range forests[n-size] {
						for _, v := range fs {
							f[a+i] = f[a+i].add(merge(u, v))
							cnt.candidates++
						}
					}
				}
			}
		}
		mins := make(profile, n+1)
		matched, windows, crosses := 0, 0, 0
		for a := range n + 1 {
			for _, u := range t[a] {
				verify(u, a, &cnt)
			}
			for _, u := range f[a] {
				verify(u, a, &cnt)
			}
			cnt.trees += len(t[a])
			cnt.forests += len(f[a])
			b := n - a
			ts, fs := values(t, n, a), values(f, n, a)
			ps := pairValues(f[a], n)
			var red, blue profile
			if a > 0 {
				red = fromTop(forests[n-1][a-1], a)
			}
			if b > 0 {
				blue = fromTop(forests[n-1][a], a)
			}
			matched += audit(a, b, ts, fs, ps, red, blue)
			half, all := regret(f[a], fs, b), regret(f[a], fs, n)
			hl, al := 0, 0
			if min(a, b) > 0 {
				al = min(a, b)/2 + 1
				if a < b || b%2 == 0 {
					hl = 1
				}
			}
			if half != hl || all != al {
				panic(fmt.Sprintf("one forest %d %d half=%d all=%d", a, b, half, all))
			}
			matched += 2
			windows += intervals(a, b, f[a])
			crosses += crossLosses(a, b, f[a], fs)
			mins[a] = ts[a]
			if ts[a] != sharp(a, b) {
				panic(fmt.Sprintf("tree %d %d got %d", a, b, ts[a]))
			}
			if table {
				fmt.Printf("%d,%d,%d,%d,%s,%s,%s,%s,%s,%d,%d\n", n, a, b, ts[a], vector(ts), vector(fs), vector(ps), vector(red), vector(blue), half, all)
			}
		}
		if !table {
			fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%s\n", n, cnt.trees, cnt.forests, cnt.candidates, cnt.frontChecks, cnt.negative, cnt.tight, matched, windows, crosses, vector(mins))
		}
	}
}

// Independent witness check. Each column contributes a different bit
// in a four-component signed byte vector. A legal move adds one fixed
// column difference. The sum must match the mask of every visited state.
func arms(a, b int) []uint32 {
	n := a + b
	g := make([]uint32, n)
	edge := func(i, j int) { g[i] |= 1 << j; g[j] |= 1 << i }
	for i := 1; i < a; i++ {
		edge(0, i)
		edge(i, a+i-1)
	}
	for i := 2*a - 1; i < n; i++ {
		edge(0, i)
	}
	return g
}

func bfs(adj []uint32, start uint32, dist []byte, queue []uint32, sums bool) (int, int) {
	dist[start] = 1
	queue = append(queue[:0], start)
	// Four disjoint seven-bit fields, so powers 1..64 fit in int8.
	packed := func(mask uint32) uint32 {
		return mask&127 | mask&(127<<7)<<1 | mask&(127<<14)<<2 | mask&(127<<21)<<3
	}
	for i := 0; i < len(queue); i++ {
		m := queue[i]
		for src := m; src != 0; src &= src - 1 {
			u := bits.TrailingZeros32(src)
			for free := adj[u] &^ m; free != 0; free &= free - 1 {
				v := bits.TrailingZeros32(free)
				next := m ^ (1 << u) ^ (1 << v)
				if dist[next] != 0 {
					continue
				}
				if sums && packed(m)-packed(1<<u)+packed(1<<v) != packed(next) {
					panic("wrong column difference")
				}
				dist[next] = dist[m] + 1
				queue = append(queue, next)
			}
		}
	}
	d := int(dist[queue[len(queue)-1]]) - 1
	for _, v := range queue {
		dist[v] = 0
	}
	return d, len(queue)
}

func choose(n, a int) int {
	v := 1
	for i := 1; i <= a; i++ {
		v = v * (n - i + 1) / i
	}
	return v
}

func witness(nmax int) {
	fmt.Println("n,configurations,targets,minimum_D")
	for n := 2; n <= nmax; n++ {
		dist := make([]byte, 1<<n)
		queue := make([]uint32, 0, choose(n, n/2))
		values := profile{}
		total := 0
		for a := 1; 2*a <= n; a++ {
			d, v := bfs(arms(a, n-a), (1<<a)-1, dist, queue, true)
			if d != sharp(a, n-a) || v != choose(n, a) {
				panic(fmt.Sprintf("arms n=%d a=%d d=%d seen=%d", n, a, d, v))
			}
			total += v
			values = append(values, d)
		}
		fmt.Printf("%d,%d,%d,%s\n", n, n/2, total, vector(values))
	}
}

func main() {
	hi := flag.Int("hi", 22, "number of vertices in the last forest")
	table := flag.Bool("table", false, "emit each minimum by target count")
	reach := flag.Int("targets", 0, "instead check legal moves on every attaining construction through n vertices")
	flag.Parse()
	if *hi < 1 || *hi > 60 || *reach < 0 || *reach == 1 || *reach > 24 || *table && *reach != 0 {
		fmt.Fprintln(os.Stderr, "use -hi 1..60, or -targets 2..24 without -table")
		os.Exit(2)
	}
	if *reach != 0 {
		witness(*reach)
		return
	}
	exact(*hi, *table)
}
