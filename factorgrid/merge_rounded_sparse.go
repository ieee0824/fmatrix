package factorgrid

import "math/bits"

// Store unrounded long-child cost + rounded local price in the high
// word. Among ties use the cut nearest the midpoint. A right-child
// tree therefore prefers larger cuts, a left-child tree smaller ones.
type roundedTree struct {
	node []uint64
	mask uint32
}

func roundedNewTree(d int, right bool) roundedTree {
	size := 1 << bits.Len(uint(d-1))
	t := roundedTree{node: make([]uint64, 2*size)}
	for i := range t.node {
		t.node[i] = ^uint64(0)
	}
	if right {
		t.mask = ^uint32(0)
	}
	return t
}

func (t roundedTree) put(k, price int) bool {
	i := len(t.node)/2 + k
	v := uint64(price)<<32 | uint64(uint32(k)^t.mask)
	if t.node[i] == v {
		return false
	}
	t.node[i] = v
	for i >>= 1; i > 0; i >>= 1 {
		w := min(t.node[2*i], t.node[2*i+1])
		if t.node[i] == w {
			break
		}
		t.node[i] = w
	}
	return true
}

type roundedQuery struct {
	plan roundedPlan
	best *roundedBest
	tree roundedTree
	lo   int
	hi   int
}

func (q roundedQuery) short(k int) int {
	z, b := q.plan, q.best
	if q.tree.mask != 0 {
		return roundedDown(z.table[b.l*z.d+k-1], z.q)
	}
	return roundedDown(z.table[k*z.d+b.h], z.q)
}

func (q roundedQuery) search(i, x, y int) {
	if x >= q.hi || y <= q.lo {
		return
	}
	if q.lo <= x && y <= q.hi {
		v := q.tree.node[i]
		w, k := int(v>>32), int(uint32(v)^q.tree.mask)
		price := w + q.short(k)
		q.best.offer(k, price)
		edge := y - 1
		if q.tree.mask != 0 {
			edge = x
		}
		bound := w + q.short(edge)
		// If k attains the local bound it also wins all local ties.
		// Otherwise equality with the global score can still improve
		// balance, so a non-strict global cut-off would be incorrect.
		if bound == price || bound > q.best.score {
			return
		}
	}
	m := (x + y) / 2
	q.search(2*i, x, m)
	q.search(2*i+1, m, y)
}

func (z roundedPlan) consider(b *roundedBest, tree roundedTree, lo, hi int) {
	if lo < hi {
		q := roundedQuery{z, b, tree, lo, hi}
		q.search(1, 0, len(tree.node)/2)
	}
}

func (z roundedPlan) sparse(s mergeSweep) {
	d := z.d
	f := roundedPrices(d)
	left := make([]roundedTree, d)
	for l := range left {
		left[l] = roundedNewTree(d, false)
	}
	right := roundedNewTree(d, true)
	peak := make([]int, d)
	head, next, raw := make([]int, d), make([]int, d), make([]int, d)
	for h := range d {
		f.advance(s, h)
		sum := 0
		for k := h; k > 0; k-- {
			sum += f.col[k]
			peak[k] = sum
		}
		for l := h - 1; l >= 0; l-- {
			// A new cut always enters, even at price zero. The visible
			// triangle has zero row sums, so the diagonal suffices.
			next[l+1], raw[l+1] = head[l], -s.delta[l*d+l]
			head[l] = 0
			for k := l + 1; k != 0; {
				rest := next[k]
				c, j := roundedDown(raw[k], z.p), -1
				if c < roundedDown(peak[k], z.p) {
					u, v := f.rise(d-l, d-k, c+roundedStep(raw[k], z.p))
					j = d - u
					// The endpoint price guarantees a successful rise.
					next[k], raw[k], head[j] = head[j], v, k
				}
				right.put(k, z.table[k*d+h]+c)
				for x := l; x > j; x-- {
					if !left[x].put(k, z.table[x*d+k-1]+c) {
						// For the previous h the prices are also
						// monotone, and cannot exceed this plateau.
						break
					}
				}
				k = rest
			}
			b := roundedBest{l, h, maxBandInt, 0}
			mid := (l + h + 1) / 2
			z.consider(&b, right, l+1, mid+1)
			z.consider(&b, left[l], mid+1, h+1)
			k := b.cut
			price := -s.delta[(k-1)*d+k-1]
			if l == 0 {
				price = peak[k]
			} else if k > l+1 && price != peak[k] {
				price = f.prefix(d-l, d-k)
			}
			z.commit(b, price)
		}
	}
}
