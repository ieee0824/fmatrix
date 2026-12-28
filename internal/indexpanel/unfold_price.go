//go:build !armprobe || (unfoldprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"bytes"
	"math/bits"

	"fmatrix/internal/arbor"
)

const (
	unfoldPrice unfoldMode = unfoldBank + 1 + iota
	unfoldRound8
	unfoldRound
	unfoldPad3
	unfoldPad7
	unfoldPad
)

// PackUnfoldPriced uses relative reader prices calibrated on ARM1176.
// Optional splits can round a single three-byte tail up to a word.
// largest = 0, 7, or 123 forbids them, allows them only for short rows,
// or allows them everywhere a signed length can still be used.
func PackUnfoldPriced(a []int8, m, k int, r *arbor.Recipe, hint, largest int) (*Ribbon, error) {
	var mode unfoldMode
	switch largest {
	case 0:
		mode = unfoldPrice
	case 7:
		mode = unfoldRound8
	case 123:
		mode = unfoldRound
	default:
		return nil, ErrShape
	}
	return packUnfold(a, m, k, r, hint, mode)
}

// PackUnfoldPad rounds eligible rows before running the ordinary Reed
// greedy packer. Each extra ID replaces a sum with its two children.
func PackUnfoldPad(a []int8, m, k int, r *arbor.Recipe, hint, largest int) (*Ribbon, error) {
	var mode unfoldMode
	switch largest {
	case 3:
		mode = unfoldPad3
	case 7:
		mode = unfoldPad7
	case 123:
		mode = unfoldPad
	default:
		return nil, ErrShape
	}
	return packUnfold(a, m, k, r, hint, mode)
}

// The last ID is the largest. A split never duplicates an active
// column. Only the two inserted children need to move left.
func unfoldSplit(row *[128]byte, t int, r *arbor.Recipe) {
	n := t - 1
	a, b := r.Pair(int(row[n]) - 128)
	for _, id := range [...]byte{byte(a), byte(b)} {
		j := n
		for j > 0 && row[j-1] > id {
			row[j] = row[j-1]
			j--
		}
		row[j] = id
		n++
	}
}

func (b *sproutBlock) unfoldRoundTails(n int, r *arbor.Recipe, mode unfoldMode) int {
	limit := uint32(123)
	if mode == unfoldPad3 {
		limit = 3
	} else if mode == unfoldPad7 {
		limit = 7
	}
	extra := 0
	for j, t := range b.cursor[:n] {
		if t&3 == 3 && t <= limit && b.row[j][t-1] >= 128 {
			unfoldSplit(&b.row[j], int(t), r)
			b.cursor[j] = t + 1
			extra++
		}
	}
	return extra
}

func unfoldPriceUnits(t int) int { return 31*(t/4) + 12*(t%4) }

// Keep the prefix prices even when truncating a group can make it
// more expensive. In particular, the longest contiguous repeat is not
// necessarily the cheapest transition; maintain its best start index.
func (b *sproutBlock) unfoldPricePlan(n int, gain *[255]byte, mode unfoldMode) int {
	cost, step, widths := b.mask[:33], b.mask[33:66], b.mask[66:98]
	cost[0] = 0
	raw, repeat := 0, -1
	for i := range n {
		t := int(b.cursor[i])
		if t >= 128 {
			return reedLong
		}
		raw += t
		single := t
		if mode != unfoldPrice && (t < 8 || mode == unfoldRound) && t < 127 && t&3 == 3 && b.row[i][t-1] >= 128 {
			single++
		}
		best := cost[i] + uint32(24+28*(single/4)+12*(single%4))
		move := uint32(1 | single<<8)
		widths[i] = 0
		if t > 0 && t <= 8 {
			options := unfoldWidths(b.row[i][:t], gain)
			widths[i] = options
			for j := i - 1; j >= max(0, i-3); j-- {
				options &= widths[j]
				if options == 0 {
					break
				}
				w := bits.LeadingZeros32(options) - 23
				h := i + 1 - j
				if mode != unfoldPrice && h != 4 && w&3 == 3 && options&(0x80>>uint(w)) != 0 {
					w++
				}
				kind := ribLine
				charge := 30 + h*unfoldPriceUnits(w)
				if w&3 != 0 && h*w&3 == 0 {
					kind = ribAcross
					charge = 30 + 31*(h*w/4)
				}
				if v := cost[j] + uint32(charge); v < best {
					best = v
					move = uint32(h|w<<8) | uint32(kind)<<16
				}
			}
		}
		if t <= 8 && i > 0 && b.cursor[i-1] == uint32(t) && bytes.Equal(b.row[i-1][:t], b.row[i][:t]) {
			if repeat < 0 || cost[i-1] < cost[repeat] {
				repeat = i - 1
			}
			if v := cost[repeat] + uint32(30+unfoldPriceUnits(single)); v < best {
				best = v
				move = uint32((i+1-repeat)|single<<8) | uint32(ribCopy)<<16
			}
		} else {
			repeat = -1
		}
		cost[i+1], step[i+1] = best, move
	}
	for next := step[n]; n > 0; {
		n -= int(byte(next))
		next, step[n] = step[n], next
	}
	return raw
}
