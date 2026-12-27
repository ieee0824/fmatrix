package coindex

// Interval describes a half-open range in the supplied column order.
// The count includes the all-zero pattern if a row actually uses it.
type Interval struct {
	Start, End int
	Q          int
}

type SuffixPlan struct {
	Parts      [MaxGroups]Interval
	Count, Fee int
}

// Each class is one distinct suffix, ordered with the newest bit first.
// gap[i] is the common length of neighbours i-1 and i in this order.
// rank is deliberately one transition behind. A row's newest bit and
// its previous rank select its current class in remap. Even the transient
// split of all 256 classes therefore only needs a byte per row.
type suffixIndex struct {
	rank           []byte
	remap          [512]byte
	gap            [256]byte
	width, classes int
}

func (s *suffixIndex) extend(old, next []byte, lo, hi byte, support *[129]uint16) {
	var seen [512]bool
	for i, v := range s.rank {
		u := s.remap[2*int(v)+int(old[i]>>lo&1)]
		s.rank[i] = u
		seen[2*int(u)+int(next[i]>>hi&1)] = true
	}

	// Stable binary partition. The common length of non-neighbouring
	// parents is the smallest intermediate gap (including skipped ones).
	var edge [512]uint16
	var common [512]byte
	var hist [129]uint16
	total := 0
	for bit := range 2 {
		first := total
		gap := byte(s.width)
		for u := range s.classes {
			gap = min(gap, s.gap[u])
			key := 2*u + bit
			if !seen[key] {
				continue
			}
			edge[total] = uint16(key)
			if total != first {
				common[total] = gap + 1
			}
			if total != 0 {
				hist[common[total]]++
			}
			total++
			gap = byte(s.width)
		}
	}

	// One class plus every boundary shorter than the requested suffix.
	// Removing the new bit cannot create more distinct strings, so it
	// suffices to test through the old maximum width plus one.
	width, q := 0, 1
	for w := 1; w <= s.width+1; w++ {
		q += int(hist[w-1])
		if q > 256 {
			break
		}
		width = w
		support[w] = uint16(q)
	}
	last := 0
	for i, key := range edge[:total] {
		if i > 0 && int(common[i]) < width {
			last++
			s.gap[last] = common[i]
		}
		s.remap[key] = byte(last)
	}
	s.width, s.classes = width, last+1
}

// PlanSuffixes partitions 1..128 distinct bit positions of a packed
// binary matrix into contiguous intervals with at most 256 patterns.
// packed is byte-major, i.e. byte g of row i is packed[g*m+i].
// The order need not match storage. step is 1 or 8 and divides len(ids).
// Minimize the interval count, then sum (12*ceil(width/8)+1)*Q, then
// prefer longer intervals starting at the right. With longest, always
// take the longest feasible final interval, ignoring the secondary cost.
func PlanSuffixes(packed []byte, m int, ids []byte, step int, longest bool) (SuffixPlan, bool) {
	var p SuffixPlan
	if m <= 0 || len(packed)%m != 0 || len(packed)/m > 16 || len(ids) < 1 || len(ids) > 128 ||
		(step != 1 && step != 8) || len(ids)%step != 0 {
		return p, false
	}
	var used [128]bool
	for _, j := range ids {
		if int(j/8) >= len(packed)/m || used[j] {
			return p, false
		}
		used[j] = true
	}
	type state struct{ count, fee, start, q int }
	var dp [129]state
	var support [129]uint16
	s := suffixIndex{rank: make([]byte, m), classes: 1}
	prev := ids[0]
	for i, cur := range ids {
		s.extend(packed[int(prev/8)*m:], packed[int(cur/8)*m:], prev&7, cur&7, &support)
		prev = cur
		end := i + 1
		if end%step != 0 {
			continue
		}
		best := state{count: MaxGroups + 1}
		for width := s.width / step * step; width >= step; width -= step {
			start := end - width
			prefix := dp[start]
			q := int(support[width])
			cost := prefix.fee + (12*((width+7)/8)+1)*q
			if prefix.count+1 < best.count || prefix.count+1 == best.count && cost < best.fee {
				best = state{prefix.count + 1, cost, start, q}
			}
			if longest {
				break
			}
		}
		dp[end] = best
	}
	n := len(ids)
	p.Count, p.Fee = dp[n].count, dp[n].fee
	for j := p.Count - 1; j >= 0; j-- {
		p.Parts[j] = Interval{dp[n].start, n, dp[n].q}
		n = dp[n].start
	}
	return p, true
}
