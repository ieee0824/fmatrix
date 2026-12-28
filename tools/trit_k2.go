//go:build ignore

// go run tools/trit_k2.go
// Finite integer checks in docs/TRIT_K2.md. No model or external packages.
package main

import (
	"flag"
	"fmt"
	"math/bits"
	"slices"
)

const holes = 256 - 243

func require(ok bool, what string) {
	if !ok {
		panic(what)
	}
}

func construction() {
	var seen [256]bool
	var words [256][6]int
	for n := range 243 {
		q := (256*n + 242) / 243
		require(!seen[q], "encoding")
		seen[q] = true
		for i, b := 0, q; i < 6; i, b = i+1, 3*b&255 {
			words[q][i] = b - 128
		}
		x := 0
		for i := range 5 {
			v := 3*words[q][i] - words[q][i+1]
			require(v%256 == 0 && v >= -256 && v <= 256, "digit")
			x = 3*x + 1 + v/256
		}
		require(x == n, "round trip")
	}
	for i := range 6 {
		d := words[0][i] + 2*words[3][i] - 3*words[2][i]
		require((i < 5 && d == 0) || (i == 5 && d == -256), "collision")
	}
}

type set [4]uint64

func (s *set) add(i int)      { s[i>>6] |= uint64(1) << (i & 63) }
func (s *set) has(i int) bool { return s[(i>>6)&3]>>(i&63)&1 != 0 }
func (s *set) size() int {
	return bits.OnesCount64(s[0]) + bits.OnesCount64(s[1]) + bits.OnesCount64(s[2]) + bits.OnesCount64(s[3])
}
func (s *set) without(t *set) set {
	return set{s[0] &^ t[0], s[1] &^ t[1], s[2] &^ t[2], s[3] &^ t[3]}
}
func (s *set) gain(t *set) int {
	return bits.OnesCount64(s[0]&t[0]) + bits.OnesCount64(s[1]&t[1]) +
		bits.OnesCount64(s[2]&t[2]) + bits.OnesCount64(s[3]&t[3])
}

// Step s, F(3s)-F(0)=3u. One mask per allowed nonempty wrap,
// sorted by decreasing u, then decreasing slope. Offsets differing
// only below g have exactly the same mask.
func masks(s int) []set {
	var all []set
	for u := 85 / s * s; u > 0; u -= s {
		for a := 256 - 256/s + u/s; a > 0; a -= 256 / s {
			g := a & -a
			for c := 0; c < 256-3*u; c += g {
				var wrap set
				for t := range 256 {
					if (a*t+c)&255 >= 256-u {
						wrap.add(t)
					}
				}
				require(wrap.size() == u && !wrap.has(0) && !wrap.has(s) && !wrap.has(2*s), "mask")
				if s == 64 {
					require((len(all) < 64) == (a == 253), "normalized root")
				}
				all = append(all, wrap)
			}
		}
	}
	return all
}

type choice struct{ index, gain int }
type cover struct {
	s            int
	masks        []set
	scratch      [6][]choice
	sorted       [6][]choice
	count        [20]int
	lower, exact int
}

func (c *cover) verify(edges set) {
	m := edges.size()
	c.count[m]++
	triples, visited, exact := 0, 0, 0
	for i := range 256 {
		if !edges.has(i) {
			continue
		}
		if edges.has(i+c.s) && edges.has(i+2*c.s) {
			triples++
		}
		if edges.has(i - c.s) {
			continue
		}
		n := 1
		for edges.has(i + n*c.s) {
			n++
			require(n <= m, "cycle")
		}
		visited += n
		exact += (2*n + 2) / 3
	}
	bound := max((2*m+2)/3, m-triples)
	require(visited == m && exact >= bound && bound > holes, "insufficient deletion bound")
	c.lower = min(c.lower, bound)
	c.exact = min(c.exact, exact)
}

// List the remaining candidates by decreasing current gain. At entry
// they are ordered by the gain at the parent. Reuse its order on ties.
// If even the other r-1 best possible choices could not compensate for
// a small gain, discard that mask. No earlier choice can be reused.
func (c *cover) rank(left set, old []choice, need, r, ceiling int) []choice {
	var freq [86]int
	tmp := c.scratch[r][:0]
	threshold := max(0, need-(r-1)*ceiling)
	peak, second := 0, 0
	for _, q := range old {
		if q.gain < threshold {
			break
		}
		q.gain = left.gain(&c.masks[q.index])
		if q.gain < threshold {
			continue
		}
		if q.gain >= peak {
			second, peak = peak, q.gain
		} else if q.gain > second {
			second = q.gain
		}
		freq[q.gain]++
		tmp = append(tmp, q)
	}
	if len(tmp) < r || r*peak < need {
		return nil
	}
	if r == 2 && peak+second < need {
		return nil
	}
	out := c.sorted[r][:len(tmp)]
	base := 0
	for i := peak; i >= threshold; i-- {
		base, freq[i] = base+freq[i], base
	}
	for _, q := range tmp {
		out[freq[q.gain]] = q
		freq[q.gain]++
	}
	return out
}

func (c *cover) search(left set, order []choice, need, r int) {
	if r == 2 {
		for i, x := range order {
			if 2*x.gain < need {
				break
			}
			tail := left.without(&c.masks[x.index])
			for _, y := range order[i+1:] {
				if x.gain+y.gain < need {
					break
				}
				if x.gain+tail.gain(&c.masks[y.index]) >= need {
					c.verify(tail.without(&c.masks[y.index]))
				}
			}
		}
		return
	}
	for i, x := range order {
		if len(order)-i < r || r*x.gain < need {
			break
		}
		if r == 5 && c.s == 64 && i >= 64 {
			break
		}
		// An upper bound from the r largest gains in this suffix.
		sum := 0
		for _, t := range order[i : i+r] {
			sum += t.gain
		}
		if sum < need {
			break
		}
		tail := left.without(&c.masks[x.index])
		remain := need - x.gain
		require(remain > 0, "cover with fewer than five masks")
		next := c.rank(tail, order[i+1:], remain, r-1, x.gain)
		if len(next) >= r-1 {
			c.search(tail, next, remain, r-1)
		}
	}
}

func checkCover() {
	sizes := [...]int{7279, 7272, 7248, 7168, 6912, 6144, 4096}
	var want [7][20]int
	want[0] = [20]int{17: 68, 18: 120, 19: 371}
	want[1] = [20]int{17: 368, 18: 3496, 19: 12968}
	for j, n := range sizes {
		c := cover{s: 1 << j, masks: masks(1 << j), lower: 256, exact: 256}
		require(len(c.masks) == n, "mask count")
		for r := 2; r <= 4; r++ {
			c.scratch[r] = make([]choice, n)
			c.sorted[r] = make([]choice, n)
		}
		order := make([]choice, n)
		for i := range order {
			order[i] = choice{i, c.masks[i].size()}
		}
		all := ^uint64(0)
		c.search(set{all, all, all, all}, order, 256-19, 5)
		fmt.Printf("step=%d masks=%d m17..19=%v", c.s, n, c.count[17:])
		if c.lower < 256 {
			fmt.Printf(" min bound=%d min exact=%d", c.lower, c.exact)
		}
		fmt.Println()
		require(c.count == want[j] && (j >= 2 || c.lower == 16), "wrap profile")
	}
}

// Direct residue counts. Row x is implicit in all tests.
type row struct {
	a, c  int
	mod   [256]uint8
	steps *[128]set
}

func (r *row) value(x int) int { return (r.a*x + r.c) & 255 }

func candidates() []row {
	var rows []row
	for a := 2; a <= 127; a++ {
		g := a & -a
		if g >= 8 {
			continue
		}
		for c := 0; c < 256; c += g {
			r := row{a: a, c: c}
			var freq [9]int
			for x := range 256 {
				r.mod[x] = uint8(r.value(x) % 3)
				freq[3*(x%3)+int(r.mod[x])]++
			}
			if slices.Min(freq[:]) >= 27 {
				rows = append(rows, r)
			}
		}
	}
	return rows
}

func graph(rows []row) [][]int {
	adj := make([][]int, len(rows))
	tests, edges := 0, 0
	for i := range rows {
		var base [256]uint8
		for x := range 256 {
			base[x] = uint8(9*(x%3)) + 3*rows[i].mod[x]
		}
		for j := i + 1; j < len(rows); j++ {
			b := &rows[j]
			if rows[i].a == b.a {
				continue
			}
			tests++
			var count [27]uint8 // x mod 3 is fixed, at most 86 entries
			for x := range 256 {
				count[base[x]+b.mod[x]]++
			}
			ok := true
			for _, v := range count {
				if v < 9 {
					ok = false
					break
				}
			}
			if ok {
				adj[i] = append(adj[i], j)
				edges++
			}
		}
	}
	fmt.Println("rows", len(rows), "pairs", tests, "edges", edges)
	require(len(rows) == 14910 && tests == 109675280 && edges == 2606132, "graph")
	return adj
}

type slopes [5]int

func canonical(a slopes) bool {
	n := 0
	for n < len(a) && a[n] != 0 {
		n++
	}
	for _, p := range a[1:n] {
		if p&1 == 0 {
			continue
		}
		inv := 1
		for p*inv&255 != 1 {
			inv += 2
		}
		var b slopes
		for i, v := range a[:n] {
			z := (v * inv) & 255
			b[i] = min(z, 256-z)
		}
		slices.Sort(b[:n])
		if slices.Compare(b[:n], a[:n]) < 0 {
			return false
		}
	}
	return true
}

// Each bin with three fixed residues has at least 9 entries, hence
// at most 256-26*9=22. With four fixed residues the upper bound is 16.
type bucket struct {
	n     int
	items [22]uint8
}

func (b *bucket) push(x int) {
	b.items[b.n] = uint8(x)
	b.n++
}

func triples(u, v *row) [27]bucket {
	var out [27]bucket
	for x := range 256 {
		out[9*(x%3)+3*int(u.mod[x])+int(v.mod[x])].push(x)
	}
	return out
}

// Build the actual 81 bins only once all 27 tests have passed.
func extend(groups *[27]bucket, next *row, out *[81]bucket) bool {
	for i := range groups {
		b := &groups[i]
		var count [3]int
		for _, x := range b.items[:b.n] {
			count[next.mod[x]]++
		}
		if count[0] < 3 || count[1] < 3 || count[2] < 3 {
			return false
		}
	}
	for i := range out {
		out[i].n = 0
	}
	for i := range groups {
		b := &groups[i]
		for _, x := range b.items[:b.n] {
			out[3*i+int(next.mod[x])].push(int(x))
		}
	}
	return true
}

func complete(groups *[81]bucket, last *row) bool {
	for i := range groups {
		b := &groups[i]
		union := 0
		for _, x := range b.items[:b.n] {
			union |= 1 << last.mod[x]
		}
		if union != 7 {
			return false
		}
	}
	return true
}

func enumerate(rows []row, adj [][]int, s *stats) {
	// Marking intersects forward adjacency lists. Each successive
	// prefix must also be canonical for its own slopes.
	first, second := make([]bool, len(rows)), make([]bool, len(rows))
	cache := map[slopes]bool{}
	allowed := func(a slopes) bool {
		ok, seen := cache[a]
		if !seen {
			ok = canonical(a)
			cache[a] = ok
		}
		return ok
	}
	for i, list := range adj {
		p := &rows[i]
		if p.c > (p.a-(p.a&-p.a)-p.c)&255 {
			continue
		}
		for _, j := range list {
			first[j] = true
		}
		for _, j := range list {
			q := &rows[j]
			if len(adj[j]) == 0 || !allowed(slopes{1, p.a, q.a}) {
				continue
			}
			bins := triples(p, q)
			for _, k := range adj[j] {
				second[k] = true
			}
			var groups [81]bucket
			nextA, keep := 0, false
			for _, k := range adj[j] {
				if !first[k] || len(adj[k]) == 0 {
					continue
				}
				t := &rows[k]
				if nextA != t.a {
					nextA = t.a
					keep = allowed(slopes{1, p.a, q.a, t.a})
				}
				if !keep || !extend(&bins, t, &groups) {
					continue
				}
				lastA, ok := 0, false
				for _, l := range adj[k] {
					if !first[l] || !second[l] {
						continue
					}
					u := &rows[l]
					if u.a != lastA {
						lastA = u.a
						ok = allowed(slopes{1, p.a, q.a, t.a, u.a})
					}
					if ok && complete(&groups, u) {
						s.check(p, q, t, u)
					}
				}
			}
			for _, k := range adj[j] {
				second[k] = false
			}
		}
		for _, j := range list {
			first[j] = false
		}
	}
}

// Mark every start of a step by d on which a particular row
// increases by the centered residue of a*d. Row 1 excludes wrap of x.
func (r *row) prepare() {
	if r.steps != nil {
		return
	}
	r.steps = new([128]set)
	for d := 1; d < 128; d++ {
		v := int(int8(r.a * d))
		for x := 0; x+d < 256; x++ {
			if r.value(x+d)-r.value(x) == v {
				r.steps[d].add(x)
			}
		}
	}
}

// Count starts of two consecutive edges using the actual step sets.
// There is no continuation past x=255.
func runs(q *set, d int) int {
	n := 0
	for j, w := range q {
		for w != 0 {
			x := j*64 + bits.TrailingZeros64(w)
			if x+d < 256 && q.has(x+d) {
				n++
			}
			w &= w - 1
		}
	}
	return n
}

type stats struct {
	families                          map[slopes]int
	classes                           [257]int
	exceptions, forcedLow, forcedHigh int
}

// Recompute both edges and residue counts from untruncated integers.
// A residue attained once forces that point into every admissible S.
func forced(rows [4]*row, d, m, n int) int {
	var freq [243]int
	var index [256]int
	for x := range 256 {
		id := x % 3
		for _, r := range rows {
			id = 3*id + ((r.a*x+r.c)%256)%3
		}
		index[x] = id
		freq[id]++
	}
	require(slices.Min(freq[:]) == 1, "not a complete profile")
	var step [256]bool
	total, pairs, yes := 0, 0, 0
	for x := 0; x+d < 256; x++ {
		ok := true
		for _, r := range rows {
			v := (r.a*d+128)%256 - 128
			diff := (r.a*(x+d)+r.c)%256 - (r.a*x+r.c)%256
			if diff != v {
				ok = false
				break
			}
		}
		if ok {
			total++
			step[x] = true
			if x >= d && step[x-d] {
				pairs++
			}
			if freq[index[x]] == 1 && freq[index[x+d]] == 1 {
				yes++
			}
		}
	}
	require(m == total && n == pairs && yes > 0, "unforced parity step")
	return yes
}

func (s *stats) check(a, b, c, e *row) {
	s.families[slopes{1, a.a, b.a, c.a, e.a}]++
	var label [32]int
	for x := range 256 {
		key := x & 1
		key = 2*key + ((a.a*x+a.c)>>8)&1
		key = 2*key + ((b.a*x+b.c)>>8)&1
		key = 2*key + ((c.a*x+c.c)>>8)&1
		key = 2*key + ((e.a*x+e.c)>>8)&1
		label[key]++
	}
	largest := slices.Max(label[:])
	require(largest < 32, "large parity label")
	s.classes[largest]++
	a.prepare()
	b.prepare()
	c.prepare()
	e.prepare()
	for d := 1; d < 128; d++ {
		var edges set
		m := 0
		for i := range edges {
			edges[i] = a.steps[d][i] & b.steps[d][i] & c.steps[d][i] & e.steps[d][i]
			m += bits.OnesCount64(edges[i])
			if m > 2*holes {
				break
			}
		}
		if m > 2*holes {
			continue
		}
		n := runs(&edges, d)
		if n == 0 || m-n > holes {
			continue
		}
		yes := forced([4]*row{a, b, c, e}, d, m, n)
		require(d == 52 && m == 14 && n == 1, "exceptional direction")
		s.exceptions++
		s.forcedLow = min(s.forcedLow, yes)
		s.forcedHigh = max(s.forcedHigh, yes)
	}
}

func checkProfiles() {
	rows := candidates()
	s := stats{families: map[slopes]int{}, forcedLow: 256}
	enumerate(rows, graph(rows), &s)
	expected := [][3]int{
		{27, 81, 3627256}, {27, 84, 7099}, {27, 86, 94313}, {27, 87, 8922},
		{28, 83, 890}, {28, 84, 1699}, {29, 84, 22}, {29, 86, 160}, {57, 86, 57}, {86, 114, 5280},
	}
	sum := 0
	for _, item := range expected {
		a := slopes{1, 3, 9, item[0], item[1]}
		fmt.Println("slopes", a, "profiles", s.families[a])
		require(s.families[a] == item[2], "family")
		sum += s.families[a]
	}
	require(len(s.families) == len(expected) && sum == 3745698, "profile count")
	require(s.classes[28] == 16 && slices.Max(s.classes[29:]) == 0, "largest class")
	fmt.Println("profiles", sum, "largest label 28 in", s.classes[28], "profiles")
	fmt.Println("exceptional pairs", s.exceptions, "forced edges", s.forcedLow, s.forcedHigh)
	require(s.exceptions == 14 && s.forcedLow == 12 && s.forcedHigh == 13, "forced edge count")
}

func main() {
	part := flag.String("part", "all", "all, cover, or profiles")
	flag.Parse()
	require(flag.NArg() == 0 && (*part == "all" || *part == "cover" || *part == "profiles"), "arguments")
	construction()
	if *part != "profiles" {
		checkCover()
	}
	if *part != "cover" {
		checkProfiles()
	}
	fmt.Println("PASS", *part)
}
