package main

// Arithmetic cross-checks for ../modes/SMALL_SHELF.md §§8–9.
// Run with go test -run '^TestSlabs' -v .
//
// Enumerate actual mask rows, not tables or all partitions of 705,432 rows.
// The arguments that give the interval forest, (12), the extension of a long
// match to whole subtrees and the component/seam charges remain proofs on
// paper. The last test maximizes a relaxation of those charges by a path DP
// instead of relying on the manuscript's case inequalities.

import (
	"math/bits"
	"slices"
	"testing"
)

type slabKind struct{ u, v int }

type slabNode struct {
	lo, mid, hi int // row interval [lo,hi), first row with the pivot set
	kind        slabKind
}

type slabTree struct {
	size  map[slabKind]int
	kids  map[slabKind][2]slabKind
	nodes map[slabKind][]slabNode
}

func slabDiff(x, y int) [2]int { return [2]int{x &^ y, y &^ x} }

// Split sorted masks at the highest changing coordinate, independently of
// any proposed list of admissible types, multiplicities or binomials.
func slabMakeTree(t *testing.T, rows []int) slabTree {
	s := slabTree{make(map[slabKind]int), make(map[slabKind][2]slabKind), make(map[slabKind][]slabNode)}
	var walk func(int, int) slabKind
	walk = func(lo, hi int) slabKind {
		if hi-lo == 1 {
			return slabKind{}
		}
		L := bits.Len(uint(rows[lo] ^ rows[hi-1]))
		mask := 1<<L - 1
		k := bits.OnesCount(uint(rows[lo] & mask))
		kind := slabKind{min(k, L-k), max(k, L-k)}
		mid := lo
		for mid < hi && rows[mid]&(1<<(L-1)) == 0 {
			mid++
		}
		if mid == lo || mid == hi {
			t.Fatalf("no pivot in [%d,%d)", lo, hi)
		}
		diff := slabDiff(rows[mid-1], rows[mid])
		if bits.OnesCount(uint(diff[0])) != kind.u || bits.OnesCount(uint(diff[1])) != kind.u {
			t.Fatalf("unequal central label %v for %v", diff, kind)
		}
		left, right := walk(lo, mid), walk(mid, hi)
		if k > L-k {
			left, right = right, left
		}
		kids := [2]slabKind{left, right}
		if size := s.size[kind]; size != 0 && (size != hi-lo || s.kids[kind] != kids) {
			t.Fatalf("inconsistent copies of %v", kind)
		}
		s.size[kind], s.kids[kind] = hi-lo, kids
		s.nodes[kind] = append(s.nodes[kind], slabNode{lo, mid, hi, kind})
		return kind
	}
	walk(0, len(rows))
	return s
}

func TestSlabsLong(t *testing.T) {
	const capWords, short = 2509, 462
	rows := masks(16, 6)
	s := slabMakeTree(t, rows)
	var order []slabKind
	parents := make(map[slabKind]int)
	for k, nodes := range s.nodes {
		if s.size[k] <= short {
			continue
		}
		order = append(order, k)
		for _, child := range s.kids[k] {
			parents[child]++
		}
		if len(nodes) < 2 {
			continue
		}
		// In the only repeated long types there is no choice of
		// orientation. Check all ranks and the two neighbours of the cut.
		first := nodes[0]
		mask := 1<<(k.u+k.v) - 1
		for _, x := range nodes {
			if k.u > 5 || k.v < 7 || bits.OnesCount(uint(rows[x.lo]&mask)) != k.u {
				t.Fatalf("unexpected repeated orientation %v", x)
			}
			if x.mid-x.lo < 2 || x.hi-x.mid < 2 ||
				slabDiff(rows[x.mid-2], rows[x.mid-1]) == slabDiff(rows[x.mid], rows[x.mid+1]) {
				t.Fatalf("ambiguous reverse at %v", x)
			}
			for j := range x.hi - x.lo {
				if (rows[x.lo+j]^rows[first.lo+j])&mask != 0 {
					t.Fatalf("rank alignment %v rank %d", x, j)
				}
			}
		}
	}
	slices.SortFunc(order, func(a, b slabKind) int {
		return s.size[b] - s.size[a]
	})
	// Reconstruct the positive terms of (13). Count child positions,
	// including the two equal children of a balanced parent.
	positive := map[slabKind]int{}
	total := 0
	for _, k := range order {
		if parents[k] > 1 {
			positive[k] = (parents[k] - 1) * (s.size[k] - short)
			total += positive[k]
		}
	}
	if len(positive) != 5 || total != 5291-5*short {
		t.Fatalf("positive weights %v, sum %d", positive, total)
	}
	for k, n := range map[slabKind]int{{5, 9}: 2002, {5, 8}: 1287, {5, 7}: 792, {4, 9}: 715, {4, 8}: 495} {
		if positive[k] != n-short {
			t.Fatalf("type %v weight %d, expected %d", k, positive[k], n-short)
		}
	}
	// Independently enumerate *every* number of surviving copies after
	// the inherited identifications. A short or redundant edge gets 462.
	// Thus this upper bound does not use the potential inequality (13).
	q := make(map[slabKind]int)
	var best, without59 [8]int
	var search func(int, int, int, bool)
	search = func(i, used, saved int, has59 bool) {
		if i == len(order) {
			for d := used; d < len(best); d++ {
				v := saved + (d-used)*short
				best[d] = max(best[d], v)
				if !has59 {
					without59[d] = max(without59[d], v)
				}
			}
			return
		}
		k, incoming := order[i], 0
		for _, p := range order[:i] {
			for _, child := range s.kids[p] {
				if child == k {
					incoming += q[p]
				}
			}
		}
		if i == 0 {
			incoming = 1
		}
		if incoming < 1 {
			t.Fatalf("bad order at %v", k)
		}
		for e := 0; e < incoming && used+e < len(best); e++ {
			q[k] = incoming - e
			search(i+1, used+e, saved+e*s.size[k], has59 || (k == (slabKind{5, 9}) && e != 0))
		}
	}
	search(0, 0, 0, false)
	required := len(rows) - capWords
	if best[5] != 5291 || best[6] != 5753 || best[7] != 6215 ||
		best[5] >= required || without59[6] >= required || best[6]-required >= short ||
		s.size[slabKind{5, 9}]-(best[6]-required) != 1748 {
		t.Fatalf("16/6 savings %v, without (5,9) %v, need %d", best, without59, required)
	}
	t.Logf("16/6: positive %v, savings %v, no (5,9) %v, slack %d", positive, best, without59, best[6]-required)
}

// A long match must cross the central cut of two nodes of identical
// type. Try all such node pairs without presupposing the winning types.
// If two mandatory portions cannot be disjoint they have the same
// output owner. Contraction must leave a forest, even after ignoring
// all the short edges. This is only a necessary condition.
func slabThreeEdges(t *testing.T, k, threshold int, target slabKind) int {
	rows := masks(15, k)
	tree := slabMakeTree(t, rows)
	type link [2]slabNode
	var links []link
	for kind, nodes := range tree.nodes {
		if tree.size[kind] <= threshold {
			continue
		}
		for i, x := range nodes {
			for _, y := range nodes[:i] {
				links = append(links, link{x, y})
			}
		}
	}
	need := len(rows) - 2509
	best := len(rows) + 1
	var check func(int, []link)
	check = func(start int, chosen []link) {
		if len(chosen) < 3 {
			for i := start; i < len(links); i++ {
				check(i+1, append(chosen, links[i]))
			}
		}
		total := (3 - len(chosen)) * threshold
		for _, e := range chosen {
			total += tree.size[e[0].kind]
		}
		if total < need {
			return
		}
		var end [6]slabNode
		var low, owner [6]int
		for i, e := range chosen {
			for j, x := range e {
				id := 2*i + j
				end[id], owner[id] = x, id
				low[id] = max(threshold+1, tree.size[x.kind]-(total-need))
			}
		}
		union := func(i, j int) bool {
			a, b := owner[i], owner[j]
			if a == b {
				return false
			}
			for h := range owner {
				if owner[h] == b {
					owner[h] = a
				}
			}
			return true
		}
		for i := range 2 * len(chosen) {
			x := end[i]
			for j, y := range end[:i] {
				size := x.hi - x.lo + y.hi - y.lo - max(0, min(x.hi, y.hi)-max(x.lo, y.lo))
				if x.mid == y.mid || low[i]+low[j] > size {
					union(i, j)
				}
			}
		}
		other, count := total, 0
		for i, e := range chosen {
			if !union(2*i, 2*i+1) {
				return // cycle
			}
			if e[0].kind == target {
				count++
				other -= tree.size[target]
			}
		}
		if count == 0 {
			t.Fatalf("15/%d: no compulsory type %v in %v", k, target, chosen)
		}
		best = min(best, (need-other+count-1)/count)
	}
	check(0, nil)
	return best
}

func TestSlabsFifteen(t *testing.T) {
	if x, y := slabThreeEdges(t, 6, 495, slabKind{5, 8}), slabThreeEdges(t, 7, 792, slabKind{6, 7}); x != 1209 || y != 1567 {
		t.Fatalf("15-wide compulsory lengths %d, %d", x, y)
	}
	// Alternative route to §9.1, even without the 16/6 bound. Count
	// every 15-wide node, then allow the d largest repeated types as
	// its d shared lengths. Distinct pairs are necessary, not sufficient.
	var count, cost [8]int
	for z := range 1 << 7 {
		k := 11 - bits.OnesCount(uint(z))
		count[min(k, 15-k)]++
	}
	total := 0
	for k := 4; k <= 7; k++ {
		rows := masks(15, k)
		tree := slabMakeTree(t, rows)
		var lengths []int
		for kind, nodes := range tree.nodes {
			for i := 1; i < len(nodes); i++ {
				// A forest on all copies of this type has at most
				// (#copies - 1) edges; a cut has a unique owner.
				lengths = append(lengths, tree.size[kind])
			}
		}
		slices.Sort(lengths)
		slices.Reverse(lengths)
		w, d := len(rows), 0
		for w > 2509 {
			w -= lengths[d]
			d++
		}
		if 2*w <= 2509 {
			t.Fatalf("15/%d insufficient half-capacity %d at d=%d", k, w, d)
		}
		if k >= 6 {
			// If every node of this type needs one more shared
			// edge, equality there must still force over half.
			// For k=7 use occupancy <= d+2 at a single address.
			next := max(w-lengths[d], (len(rows)+d+1)/(d+2))
			if 2*next <= 2509 {
				t.Fatalf("15/%d next half-capacity %d", k, next)
			}
		}
		cost[k] = d + 1
		total += count[k] * cost[k]
	}
	if total != 478 || total+count[6] != 520 || total+count[7] != 548 {
		t.Fatalf("15-wide nodes %v, prices %v, lower %d", count, cost, total)
	}
	t.Logf("15-wide nodes %v, prices %v: %d, lacking d=3 for k=6 or 7: %d, %d", count, cost, total, total+count[6], total+count[7])
}

type slabGroups struct {
	weight  [512]int
	seam    [511]slabKind
	n       map[slabKind]int
	length  [7]int
	two     [7]int
	overlap [][]int
}

// Extract labels from the last actual mask in a group and the first
// mask in the next one. The map uses both halves of a signed difference.
func slabMakeGroups(t *testing.T) slabGroups {
	var g slabGroups
	g.n = map[slabKind]int{}
	signature := map[slabKind][2]int{}
	rows := masks(22, 11)
	if len(rows) != 705432 {
		t.Fatal(len(rows))
	}
	var first [513]int
	var groups [7]int
	for j, x := range rows {
		z := x >> 13
		if j != 0 && rows[j-1]>>13 == z {
			continue
		}
		first[z] = j
		k := bits.OnesCount(uint(x & 8191))
		g.weight[z] = min(k, 13-k)
		groups[g.weight[z]]++
		if j == 0 {
			continue
		}
		d := slabDiff(rows[j-1], x)
		u := bits.OnesCount(uint(d[0]))
		kind := slabKind{u, bits.Len(uint(d[0]|d[1])) - u}
		if old, ok := signature[kind]; ok && old != d {
			t.Fatalf("two signatures for %v: %v, %v", kind, old, d)
		}
		signature[kind] = d
		g.seam[z-1] = kind
		g.n[kind]++
	}
	first[512] = len(rows)
	if groups != [7]int{0, 0, 2, 18, 72, 168, 252} {
		t.Fatal(groups)
	}
	for z, k := range g.weight {
		size := first[z+1] - first[z]
		if size <= 0 || (g.length[k] != 0 && g.length[k] != size) {
			t.Fatalf("group %d weight %d size %d", z, k, size)
		}
		g.length[k] = size
	}
	// A matched pair of disjoint pieces with >=2 rows has to use
	// two distinct pivots of the same kind. Upper-bound it by the
	// largest repeated node size and check that the two raw top
	// children do in fact share that much via a direct substring DP.
	var words [7][]int
	for k := 2; k <= 6; k++ {
		words[k] = masks(13, k)
		tree := slabMakeTree(t, words[k])
		longest := 1
		for kind, nodes := range tree.nodes {
			if len(nodes) >= 2 {
				longest = max(longest, tree.size[kind])
			}
		}
		pivot := tree.nodes[slabKind{k, 13 - k}][0].mid
		matched := overlapWord(words[k][:pivot], words[k][pivot:])
		if longest != matched {
			t.Fatalf("13/%d: same-kind cap %d, achieved %d", k, longest, matched)
		}
		g.two[k] = g.length[k] - longest
	}
	if g.length != [7]int{0, 0, 78, 286, 715, 1287, 1716} || g.two != [7]int{0, 0, 67, 231, 550, 957, 1254} {
		t.Fatalf("group lengths %v, two-piece limits %v", g.length, g.two)
	}
	// Direct signed and reversed common-substring lengths, including
	// all non-neighbouring pairs. overlapWord restores the second slice.
	g.overlap = make([][]int, len(words))
	for k := range words {
		g.overlap[k] = make([]int, len(words))
		for j := 2; j < k; j++ {
			g.overlap[j][k] = overlapWord(words[j], words[k])
			g.overlap[k][j] = g.overlap[j][k]
		}
	}
	t.Logf("groups %v, all boundary type frequencies %v", groups, g.n)
	return g
}

func (g *slabGroups) auditSeams(t *testing.T) {
	type pair [2]int
	pairs := map[slabKind]pair{}
	cc, bc := 0, 0
	for i, k := range g.seam {
		x, y := g.weight[i], g.weight[i+1]
		p := pair{min(x, y), max(x, y)}
		if old, ok := pairs[k]; ok && old != p {
			t.Fatalf("boundary %v: weights %v, %v", k, old, p)
		}
		pairs[k] = p
		if p[1] <= 3 {
			cc++
		}
		if p[0] <= 3 && p[1] == 4 {
			bc++
		}
		if i > 0 && g.seam[i-1] == k {
			t.Fatalf("both ends of group %d have type %v", i, k)
		}
	}
	for u, n := range []int{0, 0, 0, 2, 16, 56, 112, 70} {
		if u < 3 {
			continue
		}
		k := slabKind{u, 14 - u}
		if g.n[k] != n || pairs[k] != (pair{u - 1, min(6, u)}) {
			t.Fatalf("width 14: %v count %d, weights %v", k, g.n[k], pairs[k])
		}
	}
	var bestTwo, bestB, bestC, bestWide int
	for k, n := range g.n {
		p := pairs[k]
		for other, m := range g.n {
			if other != k {
				bestTwo = max(bestTwo, m+n)
			}
		}
		if p[0] == 4 || p[1] == 4 {
			bestB = max(bestB, n)
		}
		if k != (slabKind{4, 10}) && p[0] <= 3 {
			bestC = max(bestC, n)
		}
		if k.u+k.v >= 16 {
			bestWide = max(bestWide, n)
		}
		if n > 72 && k != (slabKind{6, 8}) {
			t.Fatalf("extra frequent seam %v: %d", k, n)
		}
	}
	if cc != 5 || bc != 20 || bestTwo != 182 || bestB != 56 || bestC != 2 || bestWide != 30 {
		t.Fatalf("CC,BC=%d,%d; maxima %d,%d,%d,%d", cc, bc, bestTwo, bestB, bestC, bestWide)
	}
	t.Logf("CC=%d BC=%d two seam types <=%d; incident to 4 <=%d; C except (4,10) <=%d", cc, bc, bestTwo, bestB, bestC)
}

// Each of the full or partial layers must fit in P. Allow the entire
// best substring of the two full layers even for truncated intervals.
func (g *slabGroups) bounds(t *testing.T, mask int) (int, int) {
	yes := func(k int) bool { return mask>>k&1 != 0 }
	size := []int{0, 0, 0, 0, 0, 1209, 1567}
	for k := 2; k <= 6; k++ {
		if yes(k) {
			size[k] = g.length[k]
		}
	}
	w := tableLower(mask|1<<5|1<<6, size, g.overlap)
	if w < 1984 || yes(6) && yes(4) && w < 2353 || yes(6) && yes(5) && w < 2211 ||
		yes(6) && yes(5) && yes(4) && w < 2431 || yes(6) && yes(5) && yes(3) && w < 2332 ||
		yes(6) && yes(5) && yes(4) && yes(3) && w < 2497 {
		t.Fatalf("P mask %b: capacity %d", mask, w)
	}
	return w, 2509 - w
}

// Independently maximize (#crossings - #internal cuts) in a relaxation.
// Incoming/outgoing endpoints are unused (0), P (1) or S (2,3).
// Mark 3 for S at the P-S gate selected by a ban (all gates if zero).
// Allow a seam to face either way at *every* occurrence; S-S crossings
// are free anywhere. Costs only use full-layer and two-piece capacities.
// Positive results would refute this numerical certificate but need
// not be physically realizable layouts.
func (g *slabGroups) gain(mask, fullS, room int, x, y slabKind, ban int, gate slabKind) int {
	const impossible = -10000
	prev := [4]int{0, impossible, impossible, impossible}
	for z, k := range g.weight {
		var end [4]int
		for right := range 4 {
			end[right] = impossible
			for left, score := range prev {
				cuts := 1
				if left < 2 && right < 2 && mask>>k&1 != 0 ||
					left != 1 && right != 1 && fullS>>k&1 != 0 {
					cuts = 0
				} else if left >= 2 && right >= 2 && g.two[k] > room {
					cuts = 2
				}
				if k == ban && g.two[k] > room &&
					(left == 3 && right < 2 || right == 3 && left < 2) {
					// With only one internal cut the other piece must
					// lie in P. Forbid that witness in this test.
					cuts = 2
				}
				end[right] = max(end[right], score-cuts)
			}
		}
		if z == len(g.seam) {
			return end[0]
		}
		prev = [4]int{end[0], impossible, end[2] + 1, impossible}
		if g.seam[z] == x || g.seam[z] == y {
			side := 2
			if gate == (slabKind{}) || g.seam[z] == gate {
				side = 3
			}
			prev[1] = end[side] + 1
			prev[side] = max(prev[side], end[1]+1)
		}
	}
	panic("no last group")
}

// The exceptional third-layer-in-S case uses Q and the tiny residue Z.
// Try each possible seam between P and Q. Bound (16) by counting losses
// at the union of all weight-4 groups and expensive Q endpoints.
func (g *slabGroups) tiny(t *testing.T, p int) {
	q := g.length[3]
	z := 2509 - p - q
	if z < 0 {
		return
	}
	if z > 12 || g.two[2] <= z {
		t.Fatalf("unexpected Z budget %d", z)
	}
	// Every weight-4 group has at least 1 loss: even after dropping
	// both short ends, the central substring fits in neither P nor Q.
	size := g.length
	size[4] -= 2 * z
	need := tableLower(1<<4|1<<5|1<<6, size[:], g.overlap)
	if size[4] <= 2509-p || need+q <= 2509 {
		t.Fatalf("T4 middle %d, P need %d, Q %d", size[4], need, q)
	}
	for kind := range g.n {
		gain := 0
		for _, k := range g.weight {
			if k == 4 {
				gain--
			}
		}
		for i, k := range g.seam {
			if k != kind {
				continue
			}
			l, r := g.weight[i], g.weight[i+1]
			// Either endpoint might be Q. A charge is compulsory
			// only if both would be new expensive groups. Equal kind
			// seams never touch, checked above.
			if l != 4 && r != 4 && min(g.length[l], g.length[r])-2*z > 2509-p {
				continue
			}
			gain++
		}
		if gain >= -1 {
			t.Fatalf("P/Q seam %v gains %d", kind, gain)
		}
	}
}

// Check the 513-piece case without assuming which layer has to split.
// Try deleting whole-layer-in-S options, and banning one-cut witnesses
// from one or both possible gates. A failed ban forces a fragment in P.
// For small-S-side witnesses we only need the fact that S has two ends.
func (g *slabGroups) equalCount(t *testing.T, mask, fullS, room int, x, y slabKind) {
	var any slabKind
	var forced, both [7]bool
	minS := 0
	for k := 2; k <= 6; k++ {
		if mask>>k&1 != 0 {
			continue
		}
		if fullS>>k&1 != 0 && g.gain(mask, fullS&^(1<<k), room, x, y, 0, any) < -1 {
			minS = max(minS, g.length[k])
		}
		if g.two[k] <= room || g.gain(mask, fullS, room, x, y, k, any) >= -1 {
			continue
		}
		forced[k] = true
		both[k] = x != y && x != any && y != any &&
			g.gain(mask, fullS, room, x, y, k, x) < -1 &&
			g.gain(mask, fullS, room, x, y, k, y) < -1
	}
	for s := minS; s <= room; s++ {
		size := [7]int{5: 1209, 6: 1567}
		active := mask | 1<<5 | 1<<6
		for k := 2; k <= 6; k++ {
			if mask>>k&1 != 0 {
				size[k] = g.length[k]
			} else if forced[k] {
				loss := s
				if both[k] {
					loss /= 2
				}
				size[k] = max(size[k], g.length[k]-loss)
				active |= 1 << k
			}
		}
		if need := tableLower(active, size[:], g.overlap) + s; need <= 2508 {
			t.Fatalf("513 pieces: P %b S %d seams %v/%v allow %d words, forced %v both %v", mask, s, x, y, need, forced, both)
		}
	}
}

func TestSlabsSeams(t *testing.T) {
	g := slabMakeGroups(t)
	g.auditSeams(t)
	types := []slabKind{{}}
	for k := range g.n {
		types = append(types, k)
	}
	cases, best, tightened := 0, -10000, 0
	for mask := 0; mask < 1<<7; mask += 4 {
		p, s := g.bounds(t, mask)
		if s < 0 {
			continue
		}
		fullS := 0
		for k := 2; k <= 6; k++ {
			if g.length[k] <= s {
				fullS |= 1 << k
			}
		}
		if mask>>5&3 == 3 && mask>>4&1 == 0 && fullS>>3&1 != 0 {
			g.tiny(t, p)
			fullS &^= 1 << 3 // the Q case was checked separately
		}
		for i, x := range types {
			for _, y := range types[:i+1] {
				allowed := fullS
				// At |S|=78 a full 2-layer in S occupies all of
				// it, leaving at most one P-S boundary label.
				if s == g.length[2] && x != y && y != (slabKind{}) {
					allowed &^= 1 << 2
				}
				gain := g.gain(mask, allowed, s, x, y, 0, slabKind{})
				if gain > 0 {
					t.Fatalf("P layers %b, P >=%d, S <=%d, seams %v/%v, possible gain %d", mask, p, s, x, y, gain)
				}
				cases++
				best = max(best, gain)
				if gain >= -1 && s > 0 {
					// Reduce the total budget by one and test every
					// potentially tight relaxed case separately.
					for k := 2; k <= 6; k++ {
						if g.length[k] > s-1 {
							allowed &^= 1 << k
						}
					}
					if g.gain(mask, allowed, s-1, x, y, 0, slabKind{}) >= -1 {
						g.equalCount(t, mask, allowed, s-1, x, y)
						tightened++
					}
				}
			}
		}
	}
	if best != 0 {
		t.Fatalf("ordinary full-layer witness missing: best %d", best)
	}
	if tightened == 0 {
		t.Fatal("no tight relaxed cases to check")
	}
	t.Logf("%d endpoint relaxations, maximum gain %d; at least %d pieces, %d cases of <=513 pieces ruled out at 2508 words", cases, best, len(g.weight)-best, tightened)
}

// Numerical ingredients in ../build/REVIEW.md section 6. A physical seam
// has one signed difference up to reversal. At most two types can
// border the large central interval P.
func TestSlabsLowerBudgets(t *testing.T) {
	g := slabMakeGroups(t)
	for _, tc := range []struct{ mask, groups, top, both int }{
		{1 << 6, 252, 182, 4},
		{1<<4 | 1<<5, 240, 168, 24},
	} {
		n, ca := 0, 0
		score := map[slabKind]int{}
		in := func(k int) bool { return tc.mask>>k&1 != 0 }
		for _, k := range g.weight {
			if in(k) {
				n++
			}
		}
		for i, v := range g.seam {
			x, y := g.weight[i], g.weight[i+1]
			if x <= 3 || y <= 3 {
				score[v] += 2
				if in(x) || in(y) {
					ca++
				}
			} else if in(x) || in(y) {
				score[v]++
			}
		}
		best := 0
		for k, v := range score {
			for l, w := range score {
				if k != l {
					best = max(best, v+w)
				}
			}
		}
		if n != tc.groups || best != tc.top || ca != tc.both {
			t.Fatal(tc, n, best, ca)
		}
		t.Logf("layers %b, M=%d, best two PS scores %d, SS(CA) <= %d", tc.mask, n, best, ca)
	}
	// The long block I uses only steps from weights 4..6. Even
	// if it could supply all of their substrings simultaneously,
	// two pieces of T2 need at least twelve words outside I.
	type step [2]int
	difference := func(x, y int) step {
		d := slabDiff(x, y)
		return step{min(d[0], d[1]), max(d[0], d[1])}
	}
	internal := map[step]bool{}
	for k := 6; k >= 3; k-- {
		w := masks(13, k)
		for j := 1; j < len(w); j++ {
			internal[difference(w[j-1], w[j])] = true
		}
		t2 := masks(13, 2)
		var missing []int
		for i := 1; i < len(t2); i++ {
			// Deliberately grant even unavailable steps of width <12.
			if bits.Len(uint(t2[i-1]^t2[i])) < 12 {
				internal[difference(t2[i-1], t2[i])] = true
			}
			if !internal[difference(t2[i-1], t2[i])] {
				missing = append(missing, i)
			}
		}
		if k == 3 {
			if !slices.Equal(missing, []int{66, 77}) {
				t.Fatal("when T3 is present", missing)
			}
			continue
		}
		if k != 4 {
			continue
		}
		if !slices.Equal(missing, []int{55, 66, 77}) {
			t.Fatal("when T3 is absent", missing)
		}
		type end struct {
			paid int
			edge step
		}
		// When I touches the piece it supplies either a prefix or
		// suffix (or the whole piece). Record all feasible lengths,
		// permitting internal steps to appear in any order.
		options := func(lo, hi int) []end {
			var r []end
			for _, dir := range []int{1, -1} {
				start := lo
				if dir < 0 {
					start = hi - 1
				}
				for j := 1; j <= hi-lo; j++ {
					if j == hi-lo {
						r = append(r, end{})
						break
					}
					x := difference(t2[start+(j-1)*dir], t2[start+j*dir])
					r = append(r, end{hi - lo - j, x})
					if !internal[x] {
						break
					}
				}
			}
			return r
		}
		// If one piece misses I entirely it might share all its paid
		// words with the other piece. It has length <=11, leaving a
		// piece needing >=67-l words; the bound is 55+11-l.
		mincost := len(t2)
		for l := 0; l <= 11; l++ {
			for h := l + 1; h < len(t2); h++ {
				for _, a := range options(l, h) {
					for _, b := range options(h, len(t2)) {
						cost := a.paid + b.paid
						// Both pieces could extend from the same end only if
						// they see the same first signed step out of I.
						if a.edge == b.edge {
							cost = max(a.paid, b.paid)
						}
						mincost = min(mincost, cost+l)
					}
				}
			}
		}
		if mincost != 12 {
			t.Fatalf("T2 two-piece lower bound %d", mincost)
		}
		t.Logf("T2 missing steps %v, minimum relaxed cost %d", missing, mincost)
	}
}

// Upper bounds, independent of contourCost/contourCount. Place actual
// signed coefficient vectors, check every shared address, then verify
// the adjacent differences of all 705,432 requested vectors. The first
// vector of a block fixes its one free translation.
func TestSlabsEmit(t *testing.T) {
	rows := masks(22, 11)
	for _, tc := range []struct {
		width         [7]int
		words, pieces int
	}{
		{[7]int{0, 11, 12, 13, 12, 13, 13}, 2332, 588},
		{[7]int{0, 12, 12, 13, 12, 13, 13}, 2333, 586},
		{[7]int{0, 12, 13, 13, 12, 13, 13}, 2344, 584},
		{[7]int{0, 12, 13, 14, 12, 13, 13}, 2410, 582},
		{[7]int{0, 10, 11, 12, 13, 13, 13}, 2431, 576},
		{[7]int{0, 11, 11, 12, 13, 13, 13}, 2432, 554},
		{[7]int{0, 12, 11, 12, 13, 13, 13}, 2433, 552},
		{[7]int{0, 11, 12, 12, 13, 13, 13}, 2442, 534},
		{[7]int{0, 12, 12, 12, 13, 13, 13}, 2443, 532},
		{[7]int{0, 12, 13, 12, 13, 13, 13}, 2454, 530},
		{[7]int{0, 11, 12, 13, 13, 13, 13}, 2497, 516},
		{[7]int{0, 12, 12, 13, 13, 13, 13}, 2498, 514},
		{[7]int{0, 12, 13, 13, 13, 13, 13}, 2509, 512},
		{[7]int{0, 12, 13, 14, 13, 13, 13}, 2575, 510},
	} {
		type form [14]int8
		var bias [7]form
		var base [7]int
		var table []form
		for k := 1; k <= 6; k++ {
			bias[k] = bias[k-1]
			bias[k][tc.width[k]-1]--
		}
		for k := 6; k > 0; k-- {
			for rank, low := range masks(tc.width[k], k) {
				addr := base[k] + rank
				if low < 1<<(tc.width[k]-1) {
					base[k-1] = addr + 1
				}
				f := bias[k]
				for b := low; b != 0; b &= b - 1 {
					f[bits.TrailingZeros(uint(b))]++
				}
				if addr == len(table) {
					table = append(table, f)
				} else if addr > len(table) || table[addr] != f {
					t.Fatalf("layout %+v: layer %d rank %d at %d", tc, k, rank, addr)
				}
			}
		}
		if len(table) != tc.words {
			t.Fatalf("layout %+v uses %d", tc, len(table))
		}
		delta := make([][2]int, len(table)-1)
		for i := range delta {
			for j, x := range table[i] {
				switch table[i+1][j] - x {
				case -1:
					delta[i][0] |= 1 << j
				case 1:
					delta[i][1] |= 1 << j
				case 0:
				default:
					t.Fatalf("non-unit step at %d, column %d", i, j)
				}
			}
		}
		pieces := 0
		for i := 0; i < len(rows); {
			L, k, u := 14, 0, 0
			for ; L > 0; L-- {
				k = bits.OnesCount(uint(rows[i] & (1<<L - 1)))
				u = min(k, L-k)
				if u == 0 || u < len(tc.width) && L <= tc.width[u] {
					break
				}
			}
			if L == 0 || rows[i]&(1<<L-1) != 1<<k-1 {
				t.Fatalf("bad group start at row %d", i)
			}
			end := i + 1
			for end < len(rows) && rows[end]>>L == rows[i]>>L {
				end++
			}
			for j := i; j+1 < end; j++ {
				offset := j - i
				if k != u {
					offset = end - 2 - j
				}
				if delta[base[u]+offset] != slabDiff(rows[j], rows[j+1]) {
					t.Fatalf("layout %+v: output %d in [%d,%d)", tc, j, i, end)
				}
			}
			pieces++
			i = end
		}
		if pieces != tc.pieces {
			t.Fatalf("layout %+v gave %d pieces", tc, pieces)
		}
		t.Logf("all %d rows match using %d words in %d pieces", len(rows), len(table), pieces)
	}
}
