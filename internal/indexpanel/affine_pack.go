//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe)

package indexpanel

import "math/bits"

// AffinePlan adds one flag byte per dictionary. The low bits count
// the negative scatter entries at the front. The high bit selects
// (S+H)/2 instead of (S-H)/2, with S the unsigned coefficient sum.
type AffinePlan struct{ FoundWalshPlan }
type affinePart struct {
	splitPart
	flags byte
}

// Translating the address merely permutes the words. The table can
// also be complemented globally if the transform epilogue is switched.
// In both cases keep at most half the active columns negative.
func (p *affinePart) orientation(support peelMask, rank int, move bool) (byte, peelMask) {
	count := support.width()
	best := count + 1
	n := 1
	if move {
		n = 1 << rank
	}
	var shift byte
	var delta peelMask
	for i := range n {
		x := p.book.word(byte(i))
		c := x.width()
		if min(c, count-c) < best {
			best = min(c, count-c)
			shift = byte(i)
			delta = x
			p.flags = byte(best)
			if c > best {
				p.flags |= 128
				delta = pairXor(delta, support)
			}
			if best == 0 {
				break
			}
		}
	}
	return shift, delta
}

// Labels contain the direction only. Make the address book affine
// once so the existing nearest-word and residual emitter still apply.
func (p *affinePart) finish(terms []peelMask, labels *pairLabels, beta peelMask, k, rank, d, limit int, move bool) bool {
	support := beta
	for _, b := range labels.basis[:rank] {
		for j := range b {
			support[j] |= b[j]
		}
	}
	for i := range p.book[0] {
		p.book[0][i] = pairXor(p.book[0][i], beta)
	}
	shift, negative := p.orientation(support, rank, move)
	neg := 0
	for j := range k {
		if support.bit(j) == 0 {
			continue
		}
		var v byte
		for i, x := range labels.basis[:rank] {
			v |= byte(x.bit(j)) << i
		}
		// Constant one columns are kept even though their label is zero.
		entry := walshEntry{v, byte(j)}
		if negative.bit(j) != 0 {
			p.full[p.nfull] = p.full[neg]
			p.full[neg] = entry
			neg++
		} else {
			p.full[p.nfull] = entry
		}
		p.nfull++
	}
	if neg != int(p.flags&127) {
		return false
	}
	var b walshBasis
	b.n = rank
	for i, x := range terms {
		u, r := p.near(x, labels, labels.guess[i], d)
		p.raw[i] = u
		// Only transform the address used by the scan. Copies and
		// corrections need the original, unshifted, fitted word.
		u ^= shift
		for j := range rank {
			b.rows[j][i>>5] |= uint32((u>>j)&1) << (i & 31)
		}
		for j, v := range r {
			if v != 0 {
				p.plus += bits.OnesCount32(v & x[j])
				p.minus += bits.OnesCount32(v &^ x[j])
			}
		}
		if p.plus+p.minus > limit {
			return false
		}
	}
	p.assignKeys(&b, len(terms))
	return true
}

func (p *affinePart) fit(terms []peelMask, k, start int, move bool) bool {
	h := 256 - len(terms)
	var labels pairLabels
	beta, d, ok := labels.fitAffine(terms, k, start, 8, h, 0, true, &p.book)
	if !ok {
		return false
	}
	var active peelMask
	for _, x := range terms {
		for j := range x {
			active[j] |= x[j]
		}
	}
	s := (127 - h) / 2
	limit := s + max(0, active.width()-8)*(s/8)
	return p.finish(terms, &labels, beta, k, 8, d, limit, move)
}

func affineEmit(groups []peelTable, parts *[2]affinePart, m, k int, scalar bool) *AffinePlan {
	at := 2 * m
	data := make([]byte, at+2+parts[0].size()+parts[1].size())
	for j := range parts {
		p := &parts[j]
		data[at] = p.flags
		at++
		end := at + p.size()
		p.encodeTerms(data[at:end], groups[j].terms)
		for i, u := range groups[j].code {
			data[2*i+j] = p.keys[u]
		}
		at = end
	}
	return &AffinePlan{FoundWalshPlan{m: m, k: k, data: data, scalar: scalar}}
}

// PackAffine fits two rank-eight affine dictionaries. move tries all
// address translations. blocks also changes classification and the
// fallback writer. scalar uses the portable sign/offset path.
func PackAffine(a []int8, m, k, start int, move, blocks, scalar bool) (*AffinePlan, error) {
	if start < 0 || start >= k {
		return nil, ErrShape
	}
	var groups [16]peelTable
	var n int
	var err error
	if blocks {
		n, err = jumpGroups(a, m, k, start, true, false, &groups)
	} else {
		n, err = panelGroups(a, m, k, start, true, &groups)
	}
	if err != nil {
		return nil, err
	}
	var parts [2]affinePart
	if n == 2 && parts[0].fit(groups[0].terms, k, start, move) && parts[1].fit(groups[1].terms, k, start, move) {
		return affineEmit(groups[:n], &parts, m, k, scalar), nil
	}
	var raw *MendWalshPlan
	if blocks {
		raw, err = jumpEmit(groups[:n], m, k)
	} else {
		raw, err = panelFallback(groups[:n], m, k)
	}
	if err != nil {
		return nil, err
	}
	return &AffinePlan{raw.FoundWalshPlan}, nil
}
