//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe)

package indexpanel

import "math/bits"

// The fitted dictionary contains 256 words of up to 128 bits. Keep
// the two halves of the address in separate tables (512 bytes total).
type pairBook [2][16]peelMask

func pairXor(a, b peelMask) peelMask {
	return peelMask{a[0] ^ b[0], a[1] ^ b[1], a[2] ^ b[2], a[3] ^ b[3]}
}
func (b *pairBook) word(u byte) peelMask {
	return pairXor(b[0][u&15], b[1][u>>4])
}

// The smallest distance between two words is the smallest weight
// among nonzero addresses, since the map is linear. The eight voted
// address columns are an identity matrix even for noisy inputs.
func (b *pairBook) init(basis *[8]peelMask) int {
	for h := range 2 {
		for i := range 4 {
			for j := 0; j < 1<<i; j++ {
				b[h][j|1<<i] = pairXor(b[h][j], basis[4*h+i])
			}
		}
	}
	d := 129
	for u := 1; u <= 255; u++ {
		d = min(d, b.word(byte(u)).width())
	}
	return d
}

// A distance of d/2 is already optimal, ties included. Prefer the
// observed address in a tie, then the first address visited.
func (b *pairBook) closest(x peelMask, guess byte, d int) (byte, peelMask) {
	best := guess
	r := pairXor(x, b.word(guess))
	w := r.width()
	if 2*w <= d {
		return best, r
	}
	for h := range 16 {
		base := pairXor(x, b[1][h])
		for l, v := range b[0] {
			t := pairXor(base, v)
			cost := t.width()
			if cost < w {
				best, r, w = byte(16*h+l), t, cost
				if 2*w <= d {
					return best, r
				}
			}
		}
	}
	return best, r
}

func (p *mendPart) fitPair(terms []peelMask, k int, labels *pairLabels) bool {
	var book pairBook
	d := book.init(&labels.basis)
	for j := range k {
		var code byte
		for i, v := range labels.basis {
			code |= byte(v.bit(j)) << i
		}
		if code != 0 {
			p.full[p.nfull] = walshEntry{code, byte(j)}
			p.nfull++
		}
	}
	var b walshBasis
	b.n = 8
	for i, x := range terms {
		u, r := book.closest(x, labels.guess[i], d)
		for axis := range 8 {
			b.rows[axis][i>>5] |= uint32((u>>axis)&1) << (i & 31)
		}
		// Every remaining disagreement is emitted, including errors in
		// address columns. Either sign may fill its own capacity.
		for j, w := range r {
			for ; w != 0; w &= w - 1 {
				col := 32*j + bits.TrailingZeros32(w)
				v := walshEntry{byte(i), byte(col)}
				if x.bit(col) != 0 {
					if p.nextra == len(p.extra) {
						return false
					}
					p.extra[p.nextra] = v
					p.nextra++
				} else {
					if p.ndown == len(p.down) {
						return false
					}
					p.down[p.ndown] = v
					p.ndown++
				}
			}
		}
	}
	p.assignKeys(&b, len(terms))
	for i := range p.ndown {
		p.down[i].index = p.keys[p.down[i].index]
	}
	return true
}

func (p *mendPart) discoverPair(terms []peelMask, k, start, limit int) bool {
	var active peelMask
	for _, x := range terms {
		active[0] |= x[0]
		active[1] |= x[1]
		active[2] |= x[2]
		active[3] |= x[3]
	}
	for step := range k {
		j := start + step
		if j >= k {
			j -= k
		}
		if active.bit(j) == 0 {
			continue
		}
		var labels pairLabels
		return labels.vote(terms, k, j, limit) && p.fitPair(terms, k, &labels)
	}
	return false
}

// PackPairVote retries the two-dictionary transform with a voted
// linear model. If greedy is true each part first gets a chance to
// reuse the cheaper column solver. A failed fit leaves the ordinary
// dictionaries intact. The vote count must be odd in [1,127].
func PackPairVote(a []int8, m, k, start, limit int, greedy bool) (*MendWalshPlan, error) {
	if start < 0 || start >= k || limit < 1 || limit > 127 || limit%2 == 0 {
		return nil, ErrShape
	}
	var groups [16]peelTable
	n, err := panelGroups(a, m, k, start, true, &groups)
	if err != nil {
		return nil, err
	}
	if n != 2 {
		return panelFallback(groups[:n], m, k)
	}
	var parts [2]mendPart
	for j := range parts {
		if greedy {
			if parts[j].discoverPanel(groups[j].terms, k, start, true) {
				continue
			}
			parts[j] = mendPart{}
		}
		if !parts[j].discoverPair(groups[j].terms, k, start, limit) {
			return panelFallback(groups[:n], m, k)
		}
	}
	return panelEmit(groups[:n], m, k, &parts), nil
}
