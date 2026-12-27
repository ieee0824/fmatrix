package main

import (
	"math/bits"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
)

// Independent implementation of build/WOOD.md, “1–5. The last vertex is
// the parent, never coloured. A tree can use a single extra leaf as parent.
func constructedTarget(g []uint32, red uint32, t int) (uint32, int, int) {
	n := len(g) - 1
	all := uint32(1)<<n - 1
	a, b := bits.OnesCount32(red), n-bits.OnesCount32(red)
	if t > b {
		target, cost, bound := constructedTarget(g, all^red, n-t)
		return all ^ target, cost, bound
	}
	// Groups have a single red centre. A pair has both endpoints,
	// a triple has only its two blue ends available for selection.
	var leader, mark [32]int
	var ends, adj [32]uint32
	for i := range n + 1 {
		leader[i] = i
	}
	rs, bs := red, all^red
	link := func(v int, mask uint32) {
		rs &^= 1 << v
		bs &^= mask
		ends[v] = mask
		for z := mask; z != 0; z &= z - 1 {
			leader[bits.TrailingZeros32(z)] = v
		}
	}
	u, d := 0, 0
	for z := rs; z != 0 && u < min(b-t, t); z &= z - 1 {
		v := bits.TrailingZeros32(z)
		q := g[v] & bs
		if r := q & (q - 1); r != 0 {
			link(v, q&-q|r&-r)
			u++
		}
	}
	var touching uint32
	for z := rs; z != 0; z &= z - 1 {
		touching |= g[bits.TrailingZeros32(z)]
	}
	for range b - t - u {
		q := bs & touching
		if q == 0 {
			q = bs
		}
		bs &^= q & -q
	}
	for z := rs; z != 0; z &= z - 1 {
		v := bits.TrailingZeros32(z)
		if q := g[v] & bs; q != 0 {
			link(v, q&-q|1<<v)
			d++
		}
	}
	if d > min(t, max(0, a+t-b)) || bits.OnesCount32(bs)+u+d != t {
		panic("group budget")
	}
	for v, r := range g {
		for ; r != 0; r &= r - 1 {
			w := bits.TrailingZeros32(r)
			if leader[v] != leader[w] {
				adj[leader[v]] |= 1 << leader[w]
			}
		}
	}
	// When net flow is high, count the parent edges separately.
	h, c := u+d, bits.OnesCount32(g[n])
	skipParent := abs(t-a) > c
	var votes [32]int
	var order int
	var tour func(v, p int) int
	tour = func(v, p int) int {
		start := order
		if ends[v] != 0 {
			mark[order] = v
			order++
		}
		balance := int((bs>>v)&1) - int((rs>>v)&1)
		for q := adj[v] &^ (1 << p); q != 0; q &= q - 1 {
			balance += tour(bits.TrailingZeros32(q), v)
		}
		j := order - start
		if v == n || (p == n && skipParent) || balance != 0 || j == 0 || j == h {
			return balance
		}
		if 2*j > h {
			start = order
			j = h - j
		}
		zeroVotes(votes[:h], start, j)
		return balance
	}
	if tour(n, n) != t-a || order != h {
		panic("incorrect contraction")
	}
	rot := 0
	for i := range h {
		if votes[i] < votes[rot] {
			rot = i
		}
	}
	// Independent subtree cuts on the uncontracted tree.
	var cuts [32]uint32
	var gather func(int, int) uint32
	gather = func(v, p int) uint32 {
		z := uint32(1) << v
		for q := g[v] &^ (1 << p); q != 0; q &= q - 1 {
			z |= gather(bits.TrailingZeros32(q), v)
		}
		cuts[v] = z
		return z
	}
	gather(n, n)
	best := -1
	var target uint32
	try := func(mask uint32) {
		cost := 0
		if bits.OnesCount32(mask) != t || mask&^all != 0 {
			panic("target size")
		}
		for _, s := range cuts[:n] {
			cost += abs(bits.OnesCount32(s&red) - bits.OnesCount32(s&mask))
		}
		if cost > best {
			best = cost
			target = mask
		}
	}
	for _, sign := range []int{1, -1} {
		z, odd := bs, uint32(0)
		for i, v := range mark[:h] {
			switch sign * cyclicSign((i+h-rot)%h, h) {
			case 1:
				z |= ends[v]
			case 0:
				odd = ends[v]
			}
		}
		if odd == 0 {
			try(z)
		} else {
			try(z | odd&-odd)
			try(z | (odd & (odd - 1)))
		}
	}
	lower := a + t - 1 - min(t, max(0, a+t-b))/2 + max(0, abs(t-a)-c)
	return target, best, max(lower, abs(t-a))
}

func cyclicSign(i, h int) int {
	if i < h/2 {
		return 1
	}
	if i >= (h+1)/2 {
		return -1
	}
	return 0
}

func zeroVotes(v []int, l, j int) {
	h := len(v)
	p := l + j/2
	if j%2 == 0 {
		v[p%h]++
	}
	if j%2 == h%2 {
		v[(p+h-h/2)%h]++
	}
}

// Exhaust the cyclic interval identity separately from the choice of trees.
func TestVotes(t *testing.T) {
	for h := 2; h <= 128; h++ {
		for l := range h {
			sum := make([]int, h)
			for j := 1; j <= h/2; j++ {
				v := make([]int, h)
				zeroVotes(v, l, j)
				for p := range h {
					sum[p] += cyclicSign((l+h+j-1-p)%h, h)
					if (sum[p] == 0) != (v[p] == 1) {
						t.Fatal(h, l, j, p, sum, v)
					}
				}
			}
		}
	}
}

func TestConstructedTargets(t *testing.T) {
	hi := 4
	if os.Getenv("FMATRIX_FORESTS") == "full" {
		hi = 5
	}
	count := 0
	check := func(g []uint32, red uint32) {
		for k := range len(g) {
			y, cost, bound := constructedTarget(g, red, k)
			if cost < bound || bits.OnesCount32(y) != k {
				t.Fatal(g, red, k, y, cost, bound)
			}
			count++
		}
	}
	for n := 1; n <= hi; n++ {
		for i := range numTrees(n + 1) {
			g := prufer(n+1, i)
			for x := range uint32(1) << n {
				check(g, x)
			}
		}
	}
	t.Log("all witness targets", count)
	count = 0
	rng := rand.New(rand.NewPCG(2718, 314159))
	for n := 6; n <= 31; n++ {
		for range 64 {
			g := make([]uint32, n+1)
			for i := range n {
				p := i + 1 + rng.IntN(n-i)
				g[i] |= 1 << p
				g[p] |= 1 << i
			}
			check(g, rng.Uint32()&(1<<n-1))
		}
	}
	t.Log("other target checks", count)
}

// Build free trees by adjoining a leaf, quotienting only uncoloured
// isomorphisms. A canonical parenthesized string rooted at every vertex
// avoids assuming the centre in the proposed equality characterization.
func canonicalTree(g []uint32) string {
	var encode func(int, int) string
	encode = func(v, p int) string {
		var parts []string
		for z := g[v] &^ (1 << p); z != 0; z &= z - 1 {
			parts = append(parts, encode(bits.TrailingZeros32(z), v))
		}
		slices.Sort(parts)
		return "(" + strings.Join(parts, "") + ")"
	}
	best := encode(0, 0)
	for v := 1; v < len(g); v++ {
		best = min(best, encode(v, v))
	}
	return best
}

func treeRadius(g []uint32, x uint32) int {
	var maxCost func(int, int) (profile, int)
	maxCost = func(v, p int) (profile, int) {
		c, r := profile{0}, int(x>>v&1)
		for z := g[v] &^ (1 << p); z != 0; z &= z - 1 {
			cv, rv := maxCost(bits.TrailingZeros32(z), v)
			c = merge(c, cv)
			r += rv
		}
		return branch(c, r), r
	}
	d, a := maxCost(0, 0)
	return d[a] // The artificial parent edge has zero net flow here.
}

// A monochromatic centre with one opposite leaf and a−1 same-colour
// neighbours, each with its own opposite leaf, allowing colour reversal.
func equalityShape(g []uint32, x uint32) bool {
	a := len(g) / 2
	for v, r := range g {
		if bits.OnesCount32(r) != a {
			continue
		}
		same := x
		if x>>v&1 == 0 {
			same = ^x
		}
		if bits.OnesCount32(same&r) != a-1 {
			continue
		}
		valid := true
		for z := r; z != 0; z &= z - 1 {
			q := bits.TrailingZeros32(z)
			kids := g[q] &^ (1 << v)
			valid = valid && kids&same == 0 && bits.OnesCount32(kids) == int(same>>q&1)
		}
		if valid {
			return true
		}
	}
	return false
}

func TestEvenBalancedEquality(t *testing.T) {
	hi := 8
	if os.Getenv("FMATRIX_FORESTS") == "full" {
		hi = 12
	}
	prev := map[string][]uint32{"()": {0}}
	for n := 2; n <= hi; n++ {
		next := map[string][]uint32{}
		for _, g := range prev {
			for i := range g {
				k := append(slices.Clone(g), 1<<i)
				k[i] |= 1 << (n - 1)
				next[canonicalTree(k)] = k
			}
		}
		prev = next
		if n%4 != 0 {
			continue
		}
		equal, cases := 0, 0
		for _, g := range next {
			for x := range uint32(1) << n {
				if bits.OnesCount32(x) != n/2 {
					continue
				}
				d := treeRadius(g, x)
				r := sharp(n/2, n/2)
				if d < r || (d == r) != equalityShape(g, x) {
					t.Fatal(g, x, d, r)
				}
				if d == r {
					equal++
				}
				cases++
			}
		}
		if equal == 0 {
			t.Fatal("missing attaining tree")
		}
		t.Log("vertices", n, "shapes", len(next), "colourings", cases, "attain", equal)
	}
}
