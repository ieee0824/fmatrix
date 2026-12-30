package factorgrid

// A zero-price change creates g leaves. The usual band counts how
// many held changes we take. Here we count how many *actual* parent
// slots go unused. Both bounds are valid; neither dominates the other.
// See MERGE_COMPLEMENT.md.
type budgetComplement struct {
	*budgetBand
	parents []int // held parents inside each baseline subtree
	shift   int   // upper bound on additional held parents
}

// Like refine, room excludes the residue search. Keep the entire
// earlier search, including its bounds and its charge, on failure.
func (p *budgetBracket) refineWithComplement(z *MergeSplitDesign, room uint64) MergeHierarchy {
	room = min(room, uint64(linearMax))
	if z.BandChecks >= room {
		return nil
	}
	if h := p.refine(z, room-z.BandChecks); h != nil {
		return h
	}
	return p.refineComplement(z, room)
}

// room is the total band allowance, including z.BandChecks. A second
// search never receives a fresh budget. Only full envelopes give bounds.
func (p *budgetBracket) refineComplement(z *MergeSplitDesign, room uint64) MergeHierarchy {
	room = min(room, uint64(linearMax))
	if z.BandChecks >= room {
		return nil
	}
	num, den := p.rate.n, p.rate.r
	base := uint64(p.lo.d - 1)
	n := uint64(p.lo.d - p.lo.total.leaves)
	round := (den - (num%den)*(n%den)%den) % den
	extra := z.Lower - z.PriceLower
	for extra <= uint64(linearMax)/den {
		b, charge := p.complementBand(round+extra*den, room-z.BandChecks)
		if b == nil {
			return nil
		}
		z.BandChecks += charge
		best, edits, proxy, drops := b.solve()
		if best == infinitePenalty {
			z.Lower = max(z.Lower, z.PriceLower+extra+1)
			extra = max(extra+1, 2*extra)
			continue
		}
		z.Lower = max(z.Lower, base+p.residueLower(best))
		if copies := b.recoverCopies(edits, proxy, drops, z.Lower-base); copies != nil {
			z.Balanced = true
			return p.lo.realize(copies)
		}
		break
	}
	return nil
}

// Reuse the original shelf selection and bounded-work preflight, but
// do not allocate the original DP. Recenter the jobs in place.
func (p *budgetBracket) complementBand(k, room uint64) (*budgetComplement, uint64) {
	room = min(room, uint64(linearMax))
	b := p.band(k, room, false)
	if b == nil {
		return nil, 0
	}
	fixed := uint64(len(b.t.items) + len(b.jobs))
	if fixed >= room || b.prepare(room-fixed) == 0 {
		return nil, 0
	}

	// If a type is held, its middle subtree contains no held parent:
	// the gain of any such descendant would be strictly smaller.
	t := b.t
	m := make([]int, len(t.items))
	baseline := 0
	for a := 1; a < t.side; a++ {
		for j := 1; j <= t.side-a; j++ {
			i := a*t.side + j
			m[i] = m[i-1] + m[i-t.side] + t.items[i].middle*m[i-t.side-1]
			if b.held[i] {
				m[i]++
			}
			if a+j == t.side {
				baseline += m[i]
			}
		}
	}

	// Every true path also fits the original interval. Thus one
	// job can move at most hi-lo, and all jobs together at most
	// (hi-lo)*len(jobs) <= linearMax. Since g*M <= subtree leaves,
	// each new displacement is at most twice the old magnitude.
	// This also bounds g*shift on 32-bit CPUs without first forming
	// g times the potentially very loose original shelf capacity.
	width := b.hi - b.lo
	pos, neg, added := 0, 0, 0
	jobs := b.jobs[:0]
	for _, e := range b.jobs {
		e.count = min(e.count, width/max(e.step, -e.step))
		if e.count == 0 {
			continue
		}
		a := m[e.pos-t.side-1]
		if e.step > 0 {
			added += a * e.count
			e.step += b.gain * a
			pos += e.step * e.count
		} else {
			e.step -= b.gain * a
			neg -= e.step * e.count
		}
		jobs = append(jobs, e)
	}
	b.jobs = jobs
	shift := min(added, b.copies-baseline)
	if shift < 0 {
		return nil, 0
	}
	b.copies = baseline + shift
	b.goal += b.gain * shift
	b.lo = min(0, max(-neg, b.goal-pos-b.gain*b.copies))
	b.hi = min(pos, b.goal+(b.limit-t.d)+neg)
	span := uint64(b.hi - b.lo + 1)
	if span > (room-fixed)/uint64(len(jobs)+1) {
		return nil, 0
	}
	return &budgetComplement{b, m, shift}, fixed + span*uint64(len(jobs)+1)
}

// The DP chose proxy = shelf capacity - unused. Recover the real
// take = actual parents - unused. Invalid paths still give bounds.
func (b *budgetComplement) recoverCopies(edits []int64, proxy, drops int, want uint64) []budgetCopies {
	take := int64(proxy - b.shift)
	for i, x := range edits {
		if x != 0 {
			take += x * int64(b.parents[i-b.t.side-1])
		}
	}
	if take < 0 || take > int64(b.limit) {
		return nil
	}
	if z := b.balance(edits, int(take), drops, want); z != nil {
		return z
	}
	return b.mirrorCopies(edits, int(take), drops, want)
}

// Interchanging (a,b) and (b,a) preserves the unordered multiset of
// child types, up to the same symmetry. Redistribute each pair's net
// edits among its actual parents, then rerun the original independent
// count and price check. Consumes edits, not the band's held mask.
func (b budgetBand) mirrorCopies(edits []int64, take, drops int, want uint64) []budgetCopies {
	t := b.t
	limit := t.d + drops
	parents := make([]int, len(t.items))
	for diag := t.side; diag >= 2; diag-- {
		for a := 1; 2*a <= diag; a++ {
			c := diag - a
			i, j := a*t.side+c, c*t.side+a
			if diag == t.side {
				parents[i], parents[j] = 1, 1
			}
			n, delta := parents[i], edits[i]
			if i != j {
				n += parents[j]
				delta += edits[j]
			}
			if n <= 0 || n > limit {
				return nil
			}
			if b.held[i] {
				x := min(n, take)
				delta += int64(x)
				take -= x
			}
			m := int64(n)*int64(t.items[i].middle) + delta
			if m < 0 || m > int64(limit) || m > int64(n)*int64(t.degree-2) {
				return nil
			}
			k, r := int(m)/n, int(m)%n
			for _, u := range [2]int{i, j} {
				count := parents[u]
				inc := min(r, count)
				middle := k*count + inc
				r -= inc
				edits[u] = int64(middle) - int64(count)*int64(t.items[u].middle)
				parents[u-1] += count
				parents[u-t.side] += count
				parents[u-t.side-1] += middle
				if u == j { // a diagonal type occurs only once
					break
				}
			}
		}
	}
	if take != 0 {
		return nil
	}
	b.held = make([]bool, len(b.held))
	return b.balance(edits, 0, drops, want)
}
