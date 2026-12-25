//go:build armprobe || chainbench

package blockdot

const (
	Raw8  = RightPaired8 + 1
	Walk8 = Raw8 + 1
)

// The ungrouped slots contain no valid octet, so at most 116 slots
// survive in a 4096-slot segment. Subtracting 128 tests for the next
// octet. On exhaustion the very same register holds -loose.
func countdown(groups, loose int) uint32 {
	if loose < 0 || loose > 116 || groups < 0 || groups*8+loose > sliceSlots {
		panic("blockdot: invalid bounded suffix")
	}
	if groups == 0 && loose == 0 {
		return 0
	}
	return uint32((groups+1)*128 - loose)
}

// Convert the bounded descriptors back to the former split for
// bookkeeping. The product never needs this conversion.
func (q *Octets4) unpackCount(tag int) int {
	if q.mode >= DirectAll {
		return directSplit(tag)
	}
	if q.mode == JumpWords || q.mode == JumpWalk {
		return entrySplit(tag, q.mode == JumpWords)
	}
	if q.mode < Raw8 || tag == 0 {
		return tag
	}
	return ((tag-1)>>7)<<16 | (-tag & 127)
}

func (buf *frameBuffer) beginRaw(split uint32) uint32 {
	g, n := int(split>>16), int(split&65535)
	buf.fast, buf.out = buf.out[:6*g], buf.out[6*g:]
	buf.after = len(buf.out) - n
	buf.anchor = 0
	if buf.mode >= DirectAll {
		return directCode(g, n)
	}
	return countdown(g, n)
}

// No eight-record reservoir or byte shuffling for leftovers. In Walk8
// the leading slot is a delta from the preceding anchor. The other
// seven displacements are still independent of one another.
func (buf *frameBuffer) emitRaw(final bool) {
	src := buf.input[:buf.used]
	if buf.mode >= DirectAll && len(buf.fast) == 0 {
		copy(buf.out[:len(src)], src)
		buf.out = buf.out[len(src):]
		buf.used = 0
		if final && len(buf.out) != buf.after {
			panic("blockdot: direct suffix size")
		}
		return
	}
	for len(src) >= 8 {
		if canBase(src[0]>>20, src[1]>>20, src[3]>>20, src[7]>>20) {
			dst := buf.fast
			buf.fast = putShort(dst, src, buf.mode)
			if buf.mode == Walk8 || buf.mode >= DirectAll {
				next := src[0] & 0xfff00000
				dst[0] -= buf.anchor
				buf.anchor = next
			}
			src = src[8:]
		} else {
			buf.out[0] = src[0]
			buf.out = buf.out[1:]
			src = src[1:]
		}
	}
	if !final {
		buf.used = copy(buf.input[:], src)
		return
	}
	copy(buf.out[:len(src)], src)
	buf.out = buf.out[len(src):]
	buf.used = 0
	if len(buf.fast) != 0 || len(buf.out) != buf.after {
		panic("blockdot: raw suffix size")
	}
}

// FourRemainders counts the rows whose E mod 8 includes a full quartet.
// It is used only by the ARM counter validation.
func (q *Octets4) FourRemainders() (total int) {
	extra := q.p.outside
	for _, d := range q.p.desc {
		n, rest := nextCount(d, extra)
		extra = rest
		if q.unpackCount(n)&4 != 0 {
			total++
		}
	}
	return
}
