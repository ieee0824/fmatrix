//go:build !armprobe || foldprobe

package indexpanel

// Fold the counts of one finer digit into each coarser digit. The root
// (1,m) describes the input, never a legal choice. An edge (u,v) receives
// p consecutive bins from (u/p,v) or p equally spaced bins from (u,pv).
// Choosing the least prime p dividing m/(v/u) minimizes the number of bins
// read. Each child uses at most half the width of its unique parent.
type radixFold struct {
	id, parent, width, p int
	adjacent             bool
}

func smallFactor(n int) int {
	for p := 2; p*p <= n; p++ {
		if n%p == 0 {
			return p
		}
	}
	return n
}

// Exact header minimum without a prescribed split. Combining two
// radices decreases the cost only for (2,2) and (2,3). First pair off
// twos, then at most one remaining two can profitably absorb a three.
func radixHeaders(n int) int {
	h := 0
	for n%4 == 0 {
		n /= 4
		h += 6
	}
	if n%6 == 0 {
		n /= 6
		h += 8
	}
	for n > 1 {
		p := smallFactor(n)
		h += p + 2
		n /= p
	}
	return h
}

// Constraining the split can increase the total header minimum by at
// most two. Scratch changes by multiples of eight. A closest divisor
// therefore minimizes the joint fixed cost, independently of the bits.
func radixFloor(m int) int {
	q := 1
	for i := 2; i*i <= m; i++ {
		if m%i == 0 {
			q = i
		}
	}
	if q == 1 {
		return radixInfinity.units
	}
	return 4 + 8*(q+m/q) + radixHeaders(q) + radixHeaders(m/q)
}

// All parent ids are resolved during setup, including the dummy input id
// -1. Emit a preorder, so counts can reuse the storage of a finished peer.
func (g *radixGraph) folds() []radixFold {
	last := len(g.nodes) - 1
	// Binary searches on divisors avoid a lookup table indexed by m.
	find := func(a int) int {
		lo, hi := 0, last
		for lo < hi {
			i := (lo + hi) / 2
			if g.nodes[i].at < a {
				lo = i + 1
			} else {
				hi = i
			}
		}
		return lo
	}
	head := make([]int, len(g.edges)+1)
	next := make([]int, len(g.edges))
	set := make([]radixFold, len(g.edges))
	for i, n := range g.nodes {
		for id := n.start; id < n.stop; id++ {
			e := g.edges[id]
			h := g.m / e.width
			p := smallFactor(h)
			left := n.at%p == 0
			parent := -1
			if p < h {
				a, b := i, e.to
				if left {
					a = find(n.at / p)
				} else {
					b = find(g.nodes[b].at * p)
				}
				lo, hi := g.nodes[a].start, g.nodes[a].stop
				for lo < hi {
					mid := (lo + hi) / 2
					if g.edges[mid].to < b {
						lo = mid + 1
					} else {
						hi = mid
					}
				}
				if lo >= g.nodes[a].stop || g.edges[lo].to != b {
					panic("missing radix parent")
				}
				parent = lo
			}
			set[id] = radixFold{id, parent, e.width, p, left}
			next[id] = head[parent+1]
			head[parent+1] = id + 1
		}
	}
	order := make([]radixFold, 0, len(g.edges))
	var visit func(int)
	visit = func(root int) {
		for node := head[root]; node != 0; node = next[node-1] {
			order = append(order, set[node-1])
			visit(node)
		}
	}
	visit(0)
	return order
}

// 2w positions suffice for an entire subtree rooted at a digit of width
// w, counting its w cells. The parent of w ends no later than 2m-2w.
func (f radixFold) reduce(work []uint16) []uint16 {
	w, p := f.width, f.p
	src := work[len(work)-2*w*p : len(work)-w*p]
	dst := work[len(work)-2*w : len(work)-w]
	if f.adjacent {
		switch p {
		case 2:
			for j := range dst {
				dst[j] = src[2*j] + src[2*j+1]
			}
		case 3:
			for j := range dst {
				dst[j] = src[3*j] + src[3*j+1] + src[3*j+2]
			}
		default:
			for j := range dst {
				var sum uint16
				for _, h := range src[j*p : (j+1)*p] {
					sum += h
				}
				dst[j] = sum
			}
		}
	} else {
		a, b := src[:w], src[w:2*w]
		for j := range dst {
			dst[j] = a[j] + b[j]
		}
		for offset := 2 * w; offset < len(src); offset += w {
			row := src[offset : offset+w]
			for j := range dst {
				dst[j] += row[j]
			}
		}
	}
	return dst
}

func foldedVote(counts []uint16, h, w int) radixVote {
	var errors, ones, zeros int
	switch h {
	case 2:
		// Only ties require corrections. Every other bin is unanimous.
		for _, s := range counts {
			errors += int(s & 1)
		}
		ones = (w - errors) / 2
		zeros = len(counts) - errors - ones
	case 3:
		for _, s := range counts {
			u := int(s) >> 1
			ones += u
			errors += (int(s) ^ u) & 1
		}
		zeros = len(counts) - ones
	default:
		for _, s := range counts {
			n := int(s)
			errors += min(n, h-n)
			ones += int(uint32(h-2*n) >> 31)
			zeros += int(uint32(2*n-h) >> 31)
		}
	}
	return radixVote{uint16(min(ones, 1+zeros)), uint16(errors)}
}

// Once all bins weakly prefer the same constant, every further grouping
// has that same price, with ties resolved by the same base rule.
func (g *radixGraph) foldPrices(x []int8, limit int) bool {
	folds := g.folds()
	work := make([]uint16, 2*g.m)
	end := len(g.nodes) - 1
	floor := radixFloor(g.m)
	for col := range g.k {
		w := 0
		for i := range g.m {
			a := x[i*g.k+col]
			work[i] = uint16(a)
			w += int(a)
		}
		few := min(w, g.m-w)
		constant := radixVote{errors: uint16(few)}
		if 2*w > g.m {
			constant.literals = 1
		}
		base := constant.bill(g.price)
		g.cap[col] = base
		g.tail[end*g.k+col] = base
		least := few
		for _, step := range folds {
			vote := constant
			h := g.m / step.width
			if h < 2*few && (step.parent < 0 || int(g.votes[step.parent*g.k+col].errors) != few) {
				vote = foldedVote(step.reduce(work), h, w)
			}
			if step.parent < 0 {
				least = min(least, int(vote.errors))
			}
			g.votes[step.id*g.k+col] = vote
		}
		floor += g.price * least
		if w > least {
			floor++
		}
		if floor >= limit {
			return false
		}
	}
	return true
}

// PackRadixFold uses the same bytes as PackRadix. Only the way that digit
// prices are prepared changes. It also stops when the measured error
// floor for a prefix of the columns already pays for the fallback.
func PackRadixFold(x []int8, m, k int, mode RadixMode) (*RadixPlan, error) {
	return packFold(x, m, k, mode, false)
}

func packFold(x []int8, m, k int, mode RadixMode, screen bool) (*RadixPlan, error) {
	if m < 1 || m > 65535 || k < 1 || k > 128 || len(x) != m*k || mode < RadixMin || mode > RadixGo {
		return nil, ErrShape
	}
	d := 0
	for t := range m {
		count := 0
		for _, v := range x[t*k : (t+1)*k] {
			if uint8(v) > 1 {
				return nil, ErrShape
			}
			count += int(v)
		}
		if t == 0 {
			d = count
		} else if d != count {
			d = -1
		}
	}
	price := 3
	if mode == RadixWork {
		price = 11
	}
	limit := (m + 2048) * ((k + 7) / 8)
	if d >= 0 {
		limit = d * m
	}
	p := &RadixPlan{m: m, k: k}
	if limit > 0 && !(screen && radixReject(x, m, k, price, limit)) {
		g := newRadixGraph(m, k, price)
		if len(g.nodes) > 0 && g.foldPrices(x, limit) {
			if c := g.quoted(limit, true); c.q != 0 {
				p.data = g.encode(x, c, mode)
				return p, nil
			}
		}
	}
	var err error
	if d < 0 {
		p.lut, err = PackBinaryLUT(x, m, k, 8)
	} else {
		p.direct, err = PackDirect(x, m, k)
	}
	return p, err
}
