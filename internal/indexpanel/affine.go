//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe)

package indexpanel

// The direction of an affine dictionary is determined by the same
// group counts as a linear dictionary. Its translation in the selected
// coordinates is the componentwise majority of x XOR book.word(x_P).
// A whole bad row costs only one vote in each test.
func (p *pairLabels) translation(terms []peelMask, book *pairBook, errors int) peelMask {
	var counts pairCounts
	sample := terms[:2*errors+1]
	n := min(len(sample), 127)
	for i, x := range sample[:n] {
		counts.add(x, book.word(p.guess[i]))
	}
	z := counts.atLeast(errors + 1)
	if n == len(sample) {
		return z
	}
	// Up to 14 more votes. Already decided ones no longer receive
	// votes. A remaining counter is at most 70, so it cannot wrap.
	for i, x := range sample[n:] {
		y := pairXor(x, book.word(p.guess[n+i]))
		for j := range y {
			y[j] &^= z[j]
		}
		counts.add(y, peelMask{})
	}
	return counts.atLeast(errors + 1)
}

// fitAffine returns a translate and the minimum distance between
// distinct words. No rank or coverage assumption licenses dropping
// residuals. Outside the promised class a fit is a candidate only.
func (p *pairLabels) fitAffine(terms []peelMask, k, start, r, h, insert int, fast bool, book *pairBook) (peelMask, int, bool) {
	if r < 1 || r > 8 || h < 0 || insert < 0 || len(terms) > 256 {
		return peelMask{}, 0, false
	}
	m := 1 << (r - 1)
	if h >= m || len(terms) < 2*m-h {
		return peelMask{}, 0, false
	}
	u := min(insert, len(terms)-2*m+h)
	if h+u >= m {
		return peelMask{}, 0, false
	}
	s := (m - h - u - 1) / 2
	need := s + u + 1
	if !p.selectColumns(terms, k, start, r, need, fast) {
		return peelMask{}, 0, false
	}
	p.splitVotes(terms, r, need)
	d := book.init(&p.basis)
	if r < 8 {
		d = 129
		for i := 1; i < 1<<r; i++ {
			d = min(d, book.word(byte(i)).width())
		}
	}
	if d == 0 {
		return peelMask{}, 0, false
	}
	// Any r columns cost at most s bad original rows. One extra
	// column increases that by at most floor(s/r). Include u strangers.
	return p.translation(terms, book, s+u+s/r), d, true
}
