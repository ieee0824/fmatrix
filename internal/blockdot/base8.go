//go:build armprobe || chainbench

package blockdot

import (
	"math/bits"

	"fmatrix/rowspan"
)

const (
	Split12 = FrameEight + 1
	Base8   = Split12 + 1
)

// The seven displacements take 6,7,7,8,8,8,8 bits. Because positions
// increase, one check on the last field of each width suffices.
func canBase(first, second, fourth, eighth uint32) bool {
	return second-first < 64 && fourth-first < 128 && eighth-first < 256
}

// Take the leftmost feasible interval of eight records, otherwise
// keep the first record for the absolute tail. Only eight live positions
// are needed, even when a sequence crosses several dense ranges.
func eligibleOctets(mask *slotMask, ranges []rowspan.Run, width int) int {
	var window [8]uint32
	total, next, groups := 0, 8, 0
	from := 0
	for part := 0; part <= len(ranges); part++ {
		to := width
		if part < len(ranges) {
			to = ranges[part].Start
		}
		for first := from &^ 31; first < to; first += 32 {
			x := mask[first>>5]
			if first < from {
				x &= ^uint32(0) << uint(from-first)
			}
			if first+32 > to {
				x &= (uint32(1) << uint(to-first)) - 1
			}
			for ; x != 0; x &= x - 1 {
				pos := uint32(first + bits.TrailingZeros32(x))
				window[total&7] = pos
				total++
				if total == next {
					if canBase(window[total&7], window[(total+1)&7], window[(total+3)&7], pos) {
						groups++
						next += 8
					} else {
						next++
					}
				}
			}
		}
		if part < len(ranges) {
			from = ranges[part].End
		}
	}
	return groups
}

// The upper 16 bits count the prefix in octets. The lower 16 bits
// count the unselected records, including any incomplete final octet.
// Even 512 octets cannot collide with the two dense descriptor flags.
func splitLength(mask *slotMask, ranges []rowspan.Run, width, n int) (uint32, int, int) {
	c := 0
	if n >= 8 {
		c = eligibleOctets(mask, ranges, width)
	}
	return uint32(c)<<16 | uint32(n-8*c), n / 8, c
}

func baseLength(mask *slotMask, ranges []rowspan.Run, width, n int) (uint32, int, int) {
	tag, saved, c := splitLength(mask, ranges, width, n)
	return tag, saved + c, c
}

func (buf *frameBuffer) beginOctets(count uint32) {
	n, g := int(count&65535), int(count>>16)
	width := 7
	if buf.mode >= Base8 {
		width = 6
	}
	buf.fast, buf.out = buf.out[:width*g], buf.out[width*g:]
	buf.after = len(buf.out) - (n - n/8)
}

// Identical coefficient order and identical right-table ZIP in the
// absolute control and the compact path. Positions 4..7 occupy a word.
func putOctet(out []uint32, x []uint32, relative bool) []uint32 {
	_ = x[7]
	for i := range 4 {
		out[i] = (x[2*i] & 65535) | x[2*i+1]<<16
	}
	a, b, c, d := x[0]>>20, x[1]>>20, x[2]>>20, x[3]>>20
	e, f, g, h := x[4]>>20, x[5]>>20, x[6]>>20, x[7]>>20
	if relative {
		out[4] = a | (b-a)<<26 | (c-a)<<19 | (d-a)<<12
		out[5] = (e - a) | (f-a)<<8 | (g-a)<<16 | (h-a)<<24
		return out[6:]
	}
	out[4] = a | b<<12 | c<<24
	out[5] = c>>8 | d<<4 | e<<16 | f<<28
	out[6] = f>>4 | g<<8 | h<<20
	return out[7:]
}

// At most seven unresolved records + 192 new ones occupy the front of
// the array. Its last eight words receive the absolute residuals.
func (buf *frameBuffer) emitOctets(final bool) {
	src := buf.input[:buf.used]
	pending := buf.input[248:]
	for len(src) >= 8 || final && len(src) > 0 {
		if len(src) >= 8 && canBase(src[0]>>20, src[1]>>20, src[3]>>20, src[7]>>20) {
			buf.fast = putShort(buf.fast, src, buf.mode)
			src = src[8:]
		} else {
			pending[buf.pending] = src[0]
			src = src[1:]
			buf.pending++
			if buf.pending == 8 {
				buf.out = putOctet(buf.out, pending, false)
				buf.pending = 0
			}
		}
	}
	buf.used = copy(buf.input[:], src)
	if final {
		copy(buf.out[:buf.pending], pending[:buf.pending])
		buf.out = buf.out[buf.pending:]
		buf.pending = 0
		if len(buf.fast) != 0 || len(buf.out) != buf.after {
			panic("blockdot: inconsistent octet count")
		}
	}
}

// OctetCounts reconstructs segment counts after preparation, outside
// the measured parts. In the two unsplit controls, prefix counts are zero.
func (q *Octets4) OctetCounts() (sections, octets, prefix, only int) {
	extra := q.p.outside
	for _, d := range q.p.desc {
		n, rest := nextCount(d, extra)
		extra = rest
		if n == 0 {
			continue
		}
		sections++
		n = q.unpackCount(n)
		if q.mode >= Split12 && n>>16 > 0 {
			prefix++
			if n&65535 == 0 {
				only++
			}
			n = 8*(n>>16) + (n & 65535)
		}
		octets += n / 8
	}
	return
}
