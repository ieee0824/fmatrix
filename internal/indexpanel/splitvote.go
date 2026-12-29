//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe)

package indexpanel

// Cancel opposite bits within each existing address. The number of
// cancellations is the minimum prediction error among all functions
// of the address. Stop once the new column is accepted.
func (p *pairLabels) separates(terms []peelMask, col, need int) bool {
	var balance [128]int16
	for i, x := range terms {
		u := p.guess[i] & 127
		prev := balance[u]
		v := int16(x.bit(col))*2 - 1
		balance[u] = prev + v
		if (v < 0 && prev > 0) || (v > 0 && prev < 0) {
			need--
			if need == 0 {
				return true
			}
		}
	}
	return false
}

// Full rank of the first r columns can sometimes be certified by
// the number of distinct observed addresses alone. Put each selected
// column in the next free address bit in cyclic scan order.
func (p *pairLabels) selectColumns(terms []peelMask, k, start, r, need int, fast bool) bool {
	if r < 1 || r > 8 || k < 8 || k > 128 || k%8 != 0 || start < 0 || start >= k || len(terms) > 256 || need < 1 || need > 64 || len(terms) < need+(1<<(r-1)) {
		return false
	}
	var active peelMask
	for _, x := range terms {
		active[0] |= x[0]
		active[1] |= x[1]
		active[2] |= x[2]
		active[3] |= x[3]
	}
	first := start
	for steps := 0; active.bit(first) == 0; steps++ {
		if steps == k-1 {
			return false
		}
		first++
		if first == k {
			first = 0
		}
	}
	if fast {
		word, shift := first>>5, first&31
		other, split := ((first+7)%k)>>5, min(32-shift, k-first)
		mask := byte((1 << r) - 1)
		var seen [256]bool
		count := 0
		for i, x := range terms {
			u := byte(x[word]>>shift|x[other]<<split) & mask
			p.guess[i] = u
			if !seen[u] {
				seen[u] = true
				count++
			}
		}
		if count >= (1<<(r-1))+need {
			return true
		}
	}
	clear(p.guess[:len(terms)])
	n := 0
	for step := range k {
		col := first + step
		if col >= k {
			col -= k
		}
		if active.bit(col) == 0 || !p.separates(terms, col, need) {
			continue
		}
		for i, x := range terms {
			p.guess[i] |= byte(x.bit(col)) << n
		}
		n++
		if n == r {
			return true
		}
	}
	return false
}

// One test per omitted address bit, with all candidate columns in
// parallel. A bin votes only when both bit values are present. Extra
// copies of a word cannot multiply the vote of its bin.
type splitBin struct{ ones, zeros peelMask }

func (z *splitBin) mixed() peelMask {
	return peelMask{z.ones[0] & z.zeros[0], z.ones[1] & z.zeros[1],
		z.ones[2] & z.zeros[2], z.ones[3] & z.zeros[3]}
}

func (p *pairLabels) splitVotes(terms []peelMask, r, need int) {
	n := 1 << (r - 1)
	for i := range r {
		var bins [128]splitBin
		mask := byte(1<<i) - 1
		for j, x := range terms {
			u := p.guess[j]
			t := &bins[(u&mask)|((u>>1)&^mask)]
			for w, v := range x {
				t.ones[w] |= v
				t.zeros[w] |= ^v
			}
		}
		// The seven bit planes can count 127 votes. Fold the last
		// bin into two consecutive thresholds to handle exactly 128.
		var counts pairCounts
		for j := range n - 1 {
			counts.add(bins[j].mixed(), peelMask{})
		}
		y := counts.atLeast(need)
		z := counts.atLeast(need - 1)
		for j, v := range bins[n-1].mixed() {
			y[j] |= z[j] & v
		}
		p.basis[i] = y
	}
	clear(p.basis[r:])
}

// splitLabels learns an entire binary subspace, up to a change of
// coordinates. With h missing addresses, m=2^(r-1), set need to
// ceil((m-h)/2). Correct if h + twice the sum of the r largest
// per-column error budgets is less than m. A failed assumption
// never bypasses the residual checks in fitPair.
func (p *pairLabels) splitLabels(terms []peelMask, k, start, r, h int, fast bool) bool {
	if r < 1 || r > 8 || h < 0 || h >= 1<<(r-1) {
		return false
	}
	need := ((1 << (r - 1)) - h + 1) / 2
	if !p.selectColumns(terms, k, start, r, need, fast) {
		return false
	}
	p.splitVotes(terms, r, need)
	return true
}
