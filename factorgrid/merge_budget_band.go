package factorgrid

import "slices"

// Retain the signed changes and bounds on how many times each
// marginal price is available. The relaxation is exact only when its
// choices can be rebalanced on the actual number of parent vertices.
// See MERGE_BANDS.md.
type budgetBatch struct {
	pos, step, count int
	price            uint64
}
type budgetBand struct {
	t            *budgetTable
	k, drop      uint64
	goal, limit  int
	jobs         []budgetBatch
	held         []bool
	gain, copies int
	lo, hi       int
}

// At this price let K be a cap on the total reduced cost, including
// any excess leaves. Compute an upper envelope on the number of
// parents of each type. Distributing a signed net adjustment among
// more copies can only decrease its cost. The first U changes use
// the first marginal, the next U use the second, and so on.
func (p *budgetBracket) band(k, room uint64, tiesOnly bool) *budgetBand {
	t := &p.lo
	num, den := p.rate.n, p.rate.r
	if k > uint64(linearMax) || uint64(len(t.items)) > room {
		return nil
	}
	limit := t.d + int(k/num)
	b := &budgetBand{t: t, k: k, drop: num, goal: t.d - t.total.leaves, limit: limit, held: make([]bool, len(t.items))}
	u := make([]int, len(t.items))
	for diag := t.side; diag >= 2; diag-- {
		for a := 1; a < diag; a++ {
			i := a*t.side + diag - a
			if diag == t.side {
				u[i] = 1
			}
			count, base := u[i], t.items[i].middle
			z := t.items[i-t.side-1]
			mid := int(min(int64(limit), int64(count)*int64(base)))
			for _, dir := range [2]int{1, -1} {
				left := k
				for j := base + dir; j >= 0 && j <= t.degree-2; j += dir {
					var q uint64
					if dir > 0 {
						q = movePenalty(den, z.extra+coverMarginal(j), num, uint64(z.leaves))
					} else {
						q = movePenalty(num, uint64(z.leaves), den, z.extra+coverMarginal(j+1))
					}
					n := count
					if q != 0 {
						n = int(min(uint64(n), left/q))
					}
					if n == 0 {
						break
					}
					left -= uint64(n) * q
					if dir > 0 && (!tiesOnly || q == 0) {
						mid = min(limit, mid+n)
					}
					b.jobs = append(b.jobs, budgetBatch{i, dir * z.leaves, n, q})
					if uint64(len(b.jobs)) > room {
						return nil
					}
				}
			}
			u[i-1] = min(limit, u[i-1]+count)
			u[i-t.side] = min(limit, u[i-t.side]+count)
			u[i-t.side-1] = min(limit, u[i-t.side-1]+mid)
		}
	}
	return b
}

// Hold back the largest group of identical free increments. Their
// optimal multiplicity, given the other choices, is a ceiling division.
// Each complete forest has at most limit middle children in total.
func (b *budgetBand) prepare(room uint64) uint64 {
	// Compress the free gains explicitly, so the guest needs no
	// random hash seed or map initialization during planning.
	var keys []int
	for _, e := range b.jobs {
		if e.price == 0 {
			keys = append(keys, e.step)
		}
	}
	slices.Sort(keys)
	keys = slices.Compact(keys)
	free := make([]int, len(keys))
	for _, e := range b.jobs {
		if e.price != 0 {
			continue
		}
		if e.step <= 0 {
			panic("nonpositive free marginal")
		}
		i, _ := slices.BinarySearch(keys, e.step)
		n := min(b.limit, free[i]+e.count)
		free[i] = n
		if int64(e.step)*int64(n) > int64(b.gain)*int64(b.copies) {
			b.gain, b.copies = e.step, n
		}
	}
	if b.gain == 0 {
		panic("incomplete budget band")
	}
	const large = int64(1) << 60
	var pos, neg int64
	todo := b.jobs[:0]
	for _, e := range b.jobs {
		if e.price == 0 && e.step == b.gain {
			b.held[e.pos] = true
			continue
		}
		todo = append(todo, e)
		amount := int64(e.step) * int64(e.count)
		if amount > 0 {
			pos = min(large, pos+amount)
		} else {
			neg = min(large, neg-amount)
		}
	}
	b.jobs = todo
	// Every prefix of a path of final size <= limit can use at most
	// limit-l + neg positive steps. To finish it must still be able
	// to reach goal, even with all remaining increases.
	hi := min(pos, int64(b.limit-b.t.total.leaves)+neg)
	lo := max(-neg, int64(b.goal)-pos-int64(b.gain)*int64(b.copies))
	if lo > 0 {
		panic("insufficient free growth")
	}
	span := uint64(hi - lo + 1)
	if span > uint64(linearMax) || span > room/uint64(len(b.jobs)+1) {
		return 0
	}
	b.lo, b.hi = int(lo), int(hi)
	return span * uint64(len(b.jobs)+1)
}

// Bounded min-plus update along each arithmetic progression of the
// signed step. The deque contains predecessor indices in increasing
// adjusted cost. Equal costs favor fewer changes in the current layer.
// Costs and multiplicities are at most linearMax where retained.
func (e budgetBatch) transition(old, next []uint32, used, queue []int32, cap uint64) {
	v := e.step
	stride := max(v, -v)
	for j := 0; j < min(stride, len(old)); j++ {
		front, end := 0, 0
		start := j
		if v < 0 {
			start = len(old) - 1 - j
		}
		for i := start; i >= 0 && i < len(old); i += v {
			score := func(index int) uint64 {
				p := int(queue[index])
				return uint64(old[p]) + uint64((i-p)/v)*e.price
			}
			if front < end && (i-int(queue[front]))/v > e.count {
				front++
			}
			if uint64(old[i]) <= cap {
				for front < end && score(end-1) >= uint64(old[i]) {
					end--
				}
				queue[end] = int32(i)
				end++
			}
			next[i] = uint32(cap + 1)
			if front < end {
				x := score(front)
				if x <= cap {
					next[i] = uint32(x)
					used[i] = int32((i - int(queue[front])) / v)
				}
			}
		}
	}
}

func (b *budgetBand) solve() (uint64, []int64, int, int) {
	span := b.hi - b.lo + 1
	back := make([]int32, span*len(b.jobs))
	queue := make([]int32, span)
	old, next := make([]uint32, span), make([]uint32, span)
	for j := range old {
		old[j] = uint32(b.k + 1)
	}
	old[-b.lo] = 0
	for j, e := range b.jobs {
		e.transition(old, next, back[j*span:(j+1)*span], queue, b.k)
		old, next = next, old
	}
	best, pos, take, drops := infinitePenalty, 0, 0, 0
	for j := b.hi; j >= b.lo; j-- {
		c := uint64(old[j-b.lo])
		if c > b.k {
			continue
		}
		n := 0
		if b.goal > j {
			n = 1 + (b.goal-j-1)/b.gain
		}
		if n > b.copies {
			continue
		}
		over := int64(j) + int64(n)*int64(b.gain) - int64(b.goal)
		if over > int64(b.limit-b.t.d) {
			continue
		}
		if score := c + uint64(over)*b.drop; score <= b.k && score < best {
			best, pos, take, drops = score, j-b.lo, n, int(over)
		}
	}
	if best == infinitePenalty {
		return best, nil, 0, 0
	}
	edits := make([]int64, len(b.t.items))
	for j := len(b.jobs) - 1; j >= 0; j-- {
		e := b.jobs[j]
		n := int(back[j*span+pos])
		if e.step > 0 {
			edits[e.pos] += int64(n)
		} else {
			edits[e.pos] -= int64(n)
		}
		pos -= n * e.step
	}
	if pos != -b.lo {
		panic("bad band predecessor")
	}
	return best, edits, take, drops
}

// Recount actual parents, substituting balanced arities for the net
// changes at each site. Keep an answer only if its directly charged
// split count attains the bound. No equality of the upper envelope and
// the actual populations is assumed.
func (b *budgetBand) balance(edits []int64, take, drops int, want uint64) []budgetCopies {
	t := b.t
	z := make([]budgetCopies, len(t.items))
	limit, leaves := t.d+drops, 0
	for diag := t.side; diag >= 2; diag-- {
		for a := 1; a < diag; a++ {
			i := a*t.side + diag - a
			x := &z[i]
			if diag == t.side {
				x.count = 1
			}
			if x.count <= 0 || x.count > limit {
				return nil
			}
			n := int64(x.count)
			m := n*int64(t.items[i].middle) + edits[i]
			if b.held[i] {
				add := min(x.count, take)
				m += int64(add)
				take -= add
			}
			if m < 0 || m > int64(limit) || m > n*int64(t.degree-2) {
				return nil
			}
			k, r := int(m/n), int(m%n)
			fee := uint64(x.count-r)*coverExcess(k+2) + uint64(r)*coverExcess(k+3)
			if fee > want {
				return nil
			}
			want -= fee
			x.step = k - t.items[i].middle
			x.inc = r
			for j, u := range [3]int{i - 1, i - t.side, i - t.side - 1} {
				count := x.count
				if j == 2 {
					count = int(m)
				}
				if u < t.side || u%t.side == 0 {
					leaves += count
					if leaves > limit {
						return nil
					}
				} else {
					z[u].count += count
					if z[u].count > limit {
						return nil
					}
				}
			}
		}
	}
	if want != 0 || take != 0 || leaves != limit {
		return nil
	}
	return z
}

// Each unsuccessful band excludes every integral fee through its
// upper endpoint. Start at the current rigorous lower bound. Widen
// geometrically until a path appears or the caller's work runs out.
func (p *budgetBracket) refine(z *MergeSplitDesign, room uint64) MergeHierarchy {
	t := &p.lo
	num, den := p.rate.n, p.rate.r
	base := uint64(t.d - 1)
	n := uint64(t.d - t.total.leaves)
	// ceil(num*n/den)*den - num*n, without overflowing the product.
	round := (den - (num%den)*(n%den)%den) % den
	extra := z.Lower - z.PriceLower
	room = min(room, uint64(linearMax))
widen:
	for extra <= uint64(linearMax)/den {
		k := round + extra*den
		for _, tiesOnly := range [2]bool{false, true} {
			b := p.band(k, room, tiesOnly)
			if b == nil {
				return nil
			}
			charge := uint64(len(t.items) + len(b.jobs))
			if charge >= room {
				return nil
			}
			cells := b.prepare(room - charge)
			if cells == 0 {
				return nil
			}
			room -= charge + cells
			z.BandChecks += charge + cells
			best, edits, take, drops := b.solve()
			if !tiesOnly {
				if best == infinitePenalty {
					z.Lower = z.PriceLower + extra + 1
					extra = max(extra+1, 2*extra)
					continue widen
				}
				cost := p.residueLower(best)
				if cost+base > z.PriceLower+extra {
					panic("band exceeds threshold")
				}
				// A wider band can have more (optimistic) parent slots,
				// weakening its bound. Retain all earlier lower bounds.
				z.Lower = max(cost+base, z.Lower)
			}
			// A second pass ignores parents created by paid increases.
			// It may only supply a witness, never a lower bound.
			if best != infinitePenalty {
				if copies := b.balance(edits, take, drops, z.Lower-base); copies != nil {
					z.Balanced = true
					return t.realize(copies)
				}
			}
		}
		break
	}
	return nil
}
