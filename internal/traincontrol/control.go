// Package traincontrol prices an ordered sum tree independently from
// the production planner. It stores exact activity bitmaps of signed
// coefficient classes and never enumerates equal sample-prefix triples.
package traincontrol

import (
	"errors"
	"math/bits"
	"slices"
)

var (
	errShape = errors.New("traincontrol: expected positive, conforming row-major shapes")
	errSize  = errors.New("traincontrol: index, buffer or price limit exceeded")
)

const (
	maxInt = int(^uint(0) >> 1)
	limit  = min(1<<31-2, maxInt/64)
)

// A site is a nonzero in an original row with at least two terms.
// end is exclusive. id is the last class ending here, link is a bucket
// chain. Site, class and event zero are sentinels.
type site struct {
	value              int64
	col, end, id, link int32
}

// Coordinates are active ranks. A class includes its two endpoints
// and all coefficients between them, up to a common sign.
type class struct {
	pre, suf, first, last, through int32
	count                          uint32
}

type key struct {
	value     int64
	pre, last int32
}

type branch struct {
	value       int64
	child, next int32
}

type expiry struct {
	id, lo, hi, link int32
}

type planner struct {
	k, width, words int
	fee             uint64
	source          []int
	sites           []site
	head, bucket    []int32
	nodes           []class
	tree            []branch
	sums            []int64
	masks           []uint64
	expire          []int32
	events          []expiry
	free            int32
	stack           []int32
	delta, one      []uint64
}

// Exact takes dense row-major A (m by d) and samples X (d by width).
// It minimizes nonzero operand visits + binary additions + fee times
// static binary gates. Arithmetic in AX wraps modulo 2^64. Each interval
// shares restrictions up to sign. One-sided restrictions cost nothing.
// A two-sided restriction pays fee once, even on all-zero samples.
//
// split[l*d+r-1] is the selected cut t, l < t < r, for every [l,r)
// of length at least two. Ties favor balanced active sides, then the
// smaller t. Columns used only in singleton rows are inactive. In a
// gap we cut immediately after the last active column of the left side.
//
// Let s_i be each retained row's nonzero count, T=sum s_i,
// Q=sum s_i(s_i+1)/2, k the active dimension, W=ceil(width/64).
// Positive dimensions, width and d*d <= limit and Q <= limit are
// required. Size checks bound addresses and a conservative price,
// not available RAM. No memory limit is inferred from the host.
//
// H <= Q classes use 24H bytes plus 8WH bitmap bytes. Other principal
// payloads are 24T bytes of sites, 16 bytes per simultaneously pending
// expiry (at most Q, recycled as the sweep moves left),
// 16 bytes per node in the largest one-start trie, and
// 8*(1+max s_i)*width bytes of sample sums. Add 8*k*k + 8*(k+2)*(k+1)
// for DP costs and differences, d*d ints for split, linear indexing
// arrays, and a map of one start's classes. Figures exclude capacity
// slack, slice headers, temporary growth and dictionary overhead.
//
// With B the sum of binary class counts over all active split triples,
// expected time with standard maps is O(md + d^2 + Q + width*H +
// k^3 + W*B). At most B pairs of bitmaps are intersected. For a class
// with R right endpoints, at most R disjoint strips expire. If it
// extends left, at least R+1 intervals contain the class. Otherwise
// all R endpoints share one expiry, omitted altogether when R=1.
// Each insertion or removal visits one pair per gap, and each gap
// contains at least one cut. No split scans the physical rows.
func Exact(a []int64, m, d int, x []int64, width int, fee uint32) (price uint64, split []int, err error) {
	if min(m, d, width) < 1 || len(a)%d != 0 || len(a)/d != m ||
		len(x)%width != 0 || len(x)/width != d {
		return 0, nil, errShape
	}
	if width > limit || d > limit/d {
		return 0, nil, errSize
	}
	z := planner{width: width, words: (width + 63) / 64, fee: uint64(fee)}
	rank := make([]int, d+1)
	longest, terms, extra := 0, 0, 0
	var q uint64
	for i := range m {
		s := 0
		row := a[i*d:][:d]
		for _, v := range row {
			if v != 0 {
				s++
			}
		}
		if s < 2 {
			continue
		}
		q += uint64(s) * uint64(s+1) / 2
		if q > uint64(limit) {
			return 0, nil, errSize
		}
		longest = max(longest, s)
		terms += s
		extra += s - 1
		for j, v := range row {
			if v != 0 {
				rank[j+1] = 1
			}
		}
	}
	// Even without sharing, a whole tree has at most extra gates.
	if uint64(extra) > ^uint64(0)/(3*uint64(width)+z.fee) ||
		longest+1 > maxInt/8/width || q > uint64(maxInt/16/z.words) {
		return 0, nil, errSize
	}
	for j := range d {
		if rank[j+1] != 0 {
			z.source = append(z.source, j)
		}
		rank[j+1] += rank[j]
	}
	z.k = len(z.source)
	split = make([]int, d*d)
	if z.k != 0 {
		z.index(a, m, d, terms, rank)
		z.sums = make([]int64, (longest+1)*width)
		price = z.solve(x, d, split)
	}
	if z.k < d {
		// The active endpoint cells in split already contain physical
		// cuts. Expanding them cannot overwrite a different source.
		for l := range d {
			for r := l + 2; r <= d; r++ {
				u, v := rank[l], rank[r]
				t := (l + r) / 2
				if v-u >= 2 {
					t = split[z.source[u]*d+z.source[v-1]]
				}
				split[l*d+r-1] = t
			}
		}
	}
	return price, split, nil
}

func (z *planner) index(a []int64, m, d, terms int, rank []int) {
	// One extra element permits a last singleton to be discarded.
	z.sites = make([]site, 1, terms+2)
	z.head = make([]int32, z.k)
	for i := range m {
		start := len(z.sites)
		for j, v := range a[i*d:][:d] {
			if v != 0 {
				z.sites = append(z.sites, site{value: v, col: int32(rank[j])})
			}
		}
		if len(z.sites)-start < 2 {
			z.sites = z.sites[:start]
			continue
		}
		for j := start; j < len(z.sites); j++ {
			s := &z.sites[j]
			s.end = int32(len(z.sites))
			s.link, z.head[s.col] = z.head[s.col], int32(j)
		}
	}
}

func (z *planner) retire(at int, id, lo, hi int32) {
	slot := z.free
	if slot == 0 {
		slot = int32(len(z.events))
		z.events = append(z.events, expiry{})
	} else {
		z.free = z.events[slot].link
	}
	z.events[slot] = expiry{id, lo, hi, z.expire[at]}
	z.expire[at] = slot
}

// Opening active column l extends suffixes which were indexed at the
// preceding step for each row (its next nonzero to the right). A trie
// of (prefix, last coordinate, canonical coefficient) is an exact key.
// Before the first non-self-negative coefficient, orientation is free.
func (z *planner) open(l int, x []int64) {
	for i := z.head[l]; i != 0; {
		s := &z.sites[i]
		var start int32
		if prev := z.sites[i-1]; prev.end == s.end {
			start = prev.col + 1
		}
		next := s.link
		s.link, z.bucket[start] = z.bucket[start], i
		i = next
	}
	base := int32(len(z.nodes) - 1)
	z.tree = append(z.tree[:0], branch{})
	dict := make(map[key]int32)
	// A physical occurrence covers all l' in [start,l] and all
	// exclusive ends r in [last+1,hi]. In increasing start order,
	// only a new maximum hi can add cells to this union. Its new
	// strip expires when the descending sweep reaches start-1.
	for start := 0; start <= l; start++ {
		for i := z.bucket[start]; i != 0; i = z.sites[i].link {
			var pre int32
			known, flip := false, false
			end := z.sites[i].end
			for j := i; j < end; j++ {
				s := &z.sites[j]
				v := s.value
				if !known && v != -1<<63 {
					known, flip = true, v < 0
				}
				if flip {
					v = -v
				}
				k := key{v, pre, s.col}
				id := dict[k]
				if id == 0 {
					id = int32(len(z.nodes))
					dict[k] = id
					z.nodes = append(z.nodes, class{
						pre: pre, suf: s.id, first: int32(l), last: s.col, through: s.col,
					})
					var parent int32
					if pre != 0 {
						parent = pre - base
					}
					z.tree = append(z.tree, branch{value: v, next: z.tree[parent].child})
					z.tree[parent].child = id - base
				}
				s.id, pre = id, id
				if i == j {
					continue
				}
				hi := int32(z.k)
				if j+1 != end {
					hi = z.sites[j+1].col
				}
				c := &z.nodes[id]
				// No occurrence extends to the left. Coalesce all
				// endpoints at this one start before scheduling it.
				if start == l && (c.through == c.last || c.through < 0) {
					c.through = min(c.through, -hi)
					continue
				}
				if hi > c.through {
					if start != 0 {
						z.retire(start-1, id, c.through+1, hi)
					}
					c.through = hi
				}
			}
		}
		z.bucket[start] = 0
	}
	z.activity(base, x)
	for id := base + 1; int(id) < len(z.nodes); id++ {
		c := &z.nodes[id]
		if c.pre == 0 {
			continue
		}
		if c.through < 0 {
			c.through = -c.through
			if c.through == c.last+1 {
				// Exactly one interval. Reuse the emptied buckets
				// for per-right-endpoint lists, avoiding any expiry.
				c.through, z.bucket[c.last] = z.bucket[c.last], id
				continue
			}
			if l != 0 {
				z.retire(l-1, id, c.last+1, c.through)
			}
		}
		z.rect(id, c.last+1, c.through, false)
	}
}

// Traverse the one-start trie without recursion. Only sample sums on
// the current path are needed. A class bitmap survives for all later
// queries, including those using this class as a suffix.
func (z *planner) activity(base int32, x []int64) {
	size := (len(z.nodes) - 1) * z.words
	z.masks = slices.Grow(z.masks, size-len(z.masks))[:size]
	w, depth := z.width, 0
	for u := z.tree[0].child; u != 0; {
		id := base + u
		c, edge := &z.nodes[id], z.tree[u]
		prev := z.sums[depth*w:][:w]
		next := z.sums[(depth+1)*w:][:w]
		row := x[z.source[c.last]*w:][:w]
		bitmap := z.masks[(int(id)-1)*z.words:][:z.words]
		for j := range bitmap {
			var mask uint64
			lo := j * 64
			for lane := lo; lane < min(lo+64, w); lane++ {
				s := prev[lane] + edge.value*row[lane]
				next[lane] = s
				if s != 0 {
					mask |= uint64(1) << (lane & 63)
				}
			}
			bitmap[j] = mask
			c.count += uint32(bits.OnesCount64(mask))
		}
		if edge.child != 0 {
			depth++
			u = edge.child
			continue
		}
		for z.tree[u].next == 0 {
			parent := z.nodes[base+u].pre
			if parent == 0 {
				return
			}
			u = parent - base
			depth--
		}
		u = z.tree[u].next
	}
}

// A parent class contributes once over this strip of right endpoints.
// Between successive nonzeros, every cut has the same two classes.
// Walk proper prefixes shortest first and suffixes longest first.
// A signed strip needs four updates per such gap. Differences wrap,
// while actual prices remain in the checked unsigned range. lo=0
// selects a single-interval update to the current cut differences.
func (z *planner) rect(id, lo, hi int32, remove bool) {
	n := 0
	for p := z.nodes[id].pre; p != 0; p = z.nodes[p].pre {
		z.stack[n] = p
		n++
	}
	stride := z.k + 1
	begin, end := int(lo)*stride, int(hi+1)*stride
	for n > 0 {
		n--
		left := z.stack[n]
		id = z.nodes[id].suf
		a, b := &z.nodes[left], &z.nodes[id]
		cost := z.fee + uint64(a.count) + uint64(b.count)
		p, q := (int(left)-1)*z.words, (int(id)-1)*z.words
		if z.words == 1 {
			cost += uint64(bits.OnesCount64(z.masks[p] & z.masks[q]))
		} else {
			for j := range z.words {
				cost += uint64(bits.OnesCount64(z.masks[p+j] & z.masks[q+j]))
			}
		}
		if remove {
			cost = -cost
		}
		t, u := int(a.last)+1, int(b.first)+1
		if lo == 0 {
			z.one[t] += cost
			z.one[u] -= cost
			continue
		}
		z.delta[begin+t] += cost
		z.delta[begin+u] -= cost
		z.delta[end+t] -= cost
		z.delta[end+u] += cost
	}
}

func (z *planner) solve(x []int64, d int, split []int) uint64 {
	k := z.k
	z.nodes = []class{{}}
	z.events = []expiry{{}}
	z.bucket, z.expire = make([]int32, k), make([]int32, k)
	z.stack = make([]int32, k)
	z.delta = make([]uint64, (k+2)*(k+1))
	z.one = make([]uint64, k+1)
	acc := make([]uint64, k+1)
	dp := make([]uint64, k*k)
	for l := k - 1; l >= 0; l-- {
		for i := z.expire[l]; i != 0; {
			e := z.events[i]
			z.rect(e.id, e.lo, e.hi, true)
			z.events[i].link, z.free = z.free, i
			i = e.link
		}
		z.expire[l] = 0
		z.open(l, x)
		clear(acc)
		for r := l + 2; r <= k; r++ {
			for i := z.bucket[r-1]; i != 0; i = z.nodes[i].through {
				z.rect(i, 0, 0, false)
			}
			z.bucket[r-1] = 0
			idx := l*k + r - 1
			delta := z.delta[r*(k+1):][:k+1]
			var gate uint64
			best := 0
			for t := l + 1; t < r; t++ {
				acc[t] += delta[t]
				gate += acc[t] + z.one[t]
				z.one[t] = 0
				cost := dp[l*k+t-1] + dp[t*k+r-1] + gate
				if best == 0 || cost < dp[idx] ||
					(cost == dp[idx] && min(t-l, r-t) > min(best-l, r-best)) {
					dp[idx], best = cost, t
				}
			}
			// t=r cannot cut this interval. It can terminate a strip
			// starting here, so its change matters at the next r.
			acc[r] += delta[r]
			z.one[r] = 0
			split[z.source[l]*d+z.source[r-1]] = z.source[best-1] + 1
		}
	}
	return dp[k-1]
}
