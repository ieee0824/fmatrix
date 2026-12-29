//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// Count corrections while fitting. During emission the small address
// book gives the same word again, without retaining a residual matrix.
type splitPart struct {
	walshPart
	book        pairBook
	raw         [256]byte
	plus, minus int
}

// Try a single incorrect address bit before a full search. Stop only
// with a unique minimum. A tie goes to the original exhaustive rule.
func (p *splitPart) near(x peelMask, labels *pairLabels, u byte, d int) (byte, peelMask) {
	r := pairXor(x, p.book.word(u))
	if 2*r.width() <= d {
		return u, r
	}
	for i, b := range labels.basis {
		e := pairXor(r, b)
		if 2*e.width() < d {
			return u ^ (1 << i), e
		}
	}
	return p.book.closest(x, u, d)
}

func (p *splitPart) fit(terms []peelMask, k, start int, fast, near bool) bool {
	var labels pairLabels
	h := 256 - len(terms)
	if !labels.splitLabels(terms, k, start, 8, h, fast) {
		return false
	}
	d := p.book.init(&labels.basis)
	var active peelMask
	for _, x := range terms {
		active[0] |= x[0]
		active[1] |= x[1]
		active[2] |= x[2]
		active[3] |= x[3]
	}
	for j := range k {
		var v byte
		for i, row := range labels.basis {
			v |= byte(row.bit(j)) << i
		}
		if v != 0 {
			p.full[p.nfull] = walshEntry{v, byte(j)}
			p.nfull++
		}
	}
	// In the guaranteed regime the 8 largest error counts sum to at
	// most s. Each remaining active column has at most floor(s/8).
	// A completely inactive column always has a zero fitted label.
	s := (127 - h) / 2
	capacity := s + max(0, active.width()-8)*(s/8)
	var b walshBasis
	b.n = 8
	for i, x := range terms {
		var u byte
		var r peelMask
		if near {
			u, r = p.near(x, &labels, labels.guess[i], d)
		} else {
			u, r = p.book.closest(x, labels.guess[i], d)
		}
		p.raw[i] = u
		for j := range 8 {
			b.rows[j][i>>5] |= uint32((u>>j)&1) << (i & 31)
		}
		for j, v := range r {
			if v != 0 {
				p.plus += bits.OnesCount32(v & x[j])
				p.minus += bits.OnesCount32(v &^ x[j])
			}
		}
		if p.plus+p.minus > capacity {
			return false
		}
	}
	// No corrections have been encoded yet. Both signs will use the
	// final keys after copy slots have been reserved.
	p.assignKeys(&b, len(terms))
	return true
}

func (p *splitPart) size() int { return 2 + p.walshPart.size() + 2*(p.plus+p.minus) }
func (p *splitPart) encodeTerms(dst []byte, terms []peelMask) {
	binary.LittleEndian.PutUint16(dst, uint16(p.minus))
	down := dst[2 : 2+2*p.minus]
	header := dst[2+2*p.minus:]
	p.walshPart.encode(header)
	binary.LittleEndian.PutUint16(header[3:], uint16(p.plus))
	up := header[p.walshPart.size():]
	for i, x := range terms {
		r := pairXor(x, p.book.word(p.raw[i]))
		for block, v := range r {
			for ; v != 0; v &= v - 1 {
				col := 32*block + bits.TrailingZeros32(v)
				if x.bit(col) == 1 {
					up[0], up[1] = p.keys[i], byte(col)
					up = up[2:]
				} else {
					down[0], down[1] = p.keys[i], byte(col)
					down = down[2:]
				}
			}
		}
	}
}

// PackSplitVote learns both dictionaries from the observed columns.
// The missing count used for selection assumes distinct latent words.
// Every accepted input is checked against the fitted words and gets
// exact signed corrections even if that assumption fails.
func PackSplitVote(a []int8, m, k, start int, fast, near bool) (*MendWalshPlan, error) {
	if start < 0 || start >= k {
		return nil, ErrShape
	}
	var groups [16]peelTable
	n, err := panelGroups(a, m, k, start, true, &groups)
	if err != nil {
		return nil, err
	}
	var parts [2]splitPart
	if n != 2 || !parts[0].fit(groups[0].terms, k, start, fast, near) || !parts[1].fit(groups[1].terms, k, start, fast, near) {
		return panelFallback(groups[:n], m, k)
	}
	at := 2 * m
	data := make([]byte, at+parts[0].size()+parts[1].size())
	for j := range parts {
		p := &parts[j]
		end := at + p.size()
		p.encodeTerms(data[at:end], groups[j].terms)
		for i, u := range groups[j].code {
			data[2*i+j] = p.keys[u]
		}
		at = end
	}
	return &MendWalshPlan{FoundWalshPlan: FoundWalshPlan{m: m, k: k, data: data}}, nil
}
