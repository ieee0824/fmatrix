//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// Move a chosen bit from position j to its zero-based rank i. At
// stage b its position is i + floor((j-i)/2^b)*2^b. The gaps j-i
// are nondecreasing, so the positions are strictly increasing:
// different bits never collide, including at intermediate stages.
type jumpExtract struct {
	move  [5]uint32
	shift uint
	word  int
	width uint
}

func (p *jumpExtract) init(mask uint32, word int) {
	p.word = word
	p.width = uint(bits.OnesCount32(mask))
	p.shift = uint(bits.TrailingZeros32(mask))
	if mask>>p.shift == uint32((uint64(1)<<p.width)-1) {
		return
	}
	p.shift = 32
	for i := 0; mask != 0; i++ {
		j := bits.TrailingZeros32(mask)
		mask &= mask - 1
		for b := range p.move {
			if (j-i)&(1<<b) != 0 {
				p.move[b] |= 1 << j
				j -= 1 << b
			}
		}
	}
}

// x has no bits outside the compiled support. A contiguous run needs
// only one shift. All other masks cost at most five fixed shifts.
func (p *jumpExtract) apply(x uint32) uint32 {
	if p.shift < 32 {
		return x >> p.shift
	}
	t := x & p.move[0]
	x = (x ^ t) | (t >> 1)
	t = x & p.move[1]
	x = (x ^ t) | (t >> 2)
	t = x & p.move[2]
	x = (x ^ t) | (t >> 4)
	t = x & p.move[3]
	x = (x ^ t) | (t >> 8)
	t = x & p.move[4]
	return (x ^ t) | (t >> 16)
}

func jumpWrite(dst []byte, terms []peelMask, used peelMask) {
	var parts [4]jumpExtract
	n, width := 0, 0
	for w, v := range used {
		if v == 0 {
			continue
		}
		parts[n].init(v, w)
		n++
		for ; v != 0; v &= v - 1 {
			dst[width] = byte(32*w + bits.TrailingZeros32(v))
			width++
		}
	}
	size := (width + 7) / 8
	dst = dst[8*size:]
	for _, x := range terms {
		// Store a compacted word and carry the partial high byte
		// into the next. Ordered writes need only one scratch word
		// past the 16-byte payload, even for a 7-bit offset.
		var tmp [20]byte
		pos := uint(0)
		for i := range n {
			p := &parts[i]
			v := p.apply(x[p.word])
			at, shift := pos>>3, pos&7
			tmp[at] |= byte(v << shift)
			binary.LittleEndian.PutUint32(tmp[at+1:], v>>(8-shift))
			pos += p.width
		}
		copy(dst[:size], tmp[:size])
		dst = dst[size:]
	}
}

// Write the same StripWeave order and padding as emitPeel. Build
// each extraction program once for all prototypes of a dictionary.
func jumpEmit(groups []peelTable, m, k int) (*MendWalshPlan, error) {
	n := len(groups)
	header := stripHeader + 4*n
	var counts [16]int
	var used [16]peelMask
	end, peak := header, 0
	for i, g := range groups {
		counts[i] = len(g.terms)
		for _, x := range g.terms {
			used[i][0] |= x[0]
			used[i][1] |= x[1]
			used[i][2] |= x[2]
			used[i][3] |= x[3]
		}
		if used[i] == (peelMask{}) {
			used[i][0] = 1
		}
		size := (used[i].width() + 7) / 8
		end += (8 + counts[i]) * size
		peak = max(peak, size)
	}
	order := stripChoose(counts[:n], StripWeave)
	data := make([]byte, end+m*n)
	data[0] = byte(n-1) | byte(peak-1)<<4
	binary.LittleEndian.PutUint16(data[1:], uint16(order.step))
	binary.LittleEndian.PutUint16(data[3:], uint16(order.end))
	at := header
	for j, g := range order.ids[:n] {
		p, off := groups[g], order.offsets[j]
		w := used[g].width()
		h := stripHeader + 4*j
		data[h], data[h+1], data[h+2], data[h+3] = byte(w), byte(g), off, byte(counts[g]-1)
		to := at + (8+counts[g])*((w+7)/8)
		jumpWrite(data[at:to], p.terms, used[g])
		at = to
		for i, v := range p.code {
			if int(v) >= counts[g] {
				return nil, ErrShape
			}
			data[end+i*n+j] = off + v
		}
	}
	raw := &BitCutPlan{m, k, data}
	return &MendWalshPlan{FoundWalshPlan: FoundWalshPlan{m: m, k: k, ordinary: raw}}, nil
}

// PackJumpWords isolates the new writer with the original partition
// (panel=true) or combines it with either refinement optimization.
func PackJumpWords(a []int8, m, k, start int, panel, steps, skip bool) (*MendWalshPlan, error) {
	if start < 0 || start >= k {
		return nil, ErrShape
	}
	var groups [16]peelTable
	var n int
	var err error
	if panel {
		n, err = panelGroups(a, m, k, start, true, &groups)
	} else {
		n, err = jumpGroups(a, m, k, start, steps, skip, &groups)
	}
	if err != nil {
		return nil, err
	}
	return jumpEmit(groups[:n], m, k)
}
