//go:build armprobe || chainbench

package blockdot

// Only the final, already sized coefficient streams are allocated.
// Countdown modes still have to transform their counts with no savings.
func prepareFrameStream(src []int8, m, k, mode int) (*Octets4, error) {
	sizing := sparseEncoding{mode: mode}
	p, err := allocateChain4(src, m, k, false, false, nil, &sizing)
	if err != nil {
		return nil, err
	}
	if p.stride != 0 {
		segments := len(p.desc) / p.m
		if sizing.saved == 0 && mode < Raw8 {
			p.writeChain(src, segments)
		} else {
			p.writeFrameStream(src, segments, &sizing)
		}
	}
	return &Octets4{p: p, mode: mode, records: len(p.sparse) + sizing.saved, groups: sizing.groups}, nil
}

// A maximum of 60 unresolved records precedes each append of at most
// 192 records. The fixed buffer is independent of the matrix dimensions.
type frameBuffer struct {
	input          [256]uint32
	used           int
	out            []uint32
	mode           int
	fast           []uint32
	pending, after int
	anchor         uint32
}

func (buf *frameBuffer) drain(threshold int) {
	if buf.mode >= Raw8 {
		buf.emitRaw(threshold == 1)
		return
	}
	if buf.mode >= Split12 {
		buf.emitOctets(threshold == 1)
		return
	}
	n, rest := drainFrames(buf.out, buf.input[:buf.used], threshold)
	buf.out = buf.out[n:]
	buf.used = copy(buf.input[:], rest)
}

func (buf *frameBuffer) gap(row []int8, first, end int) {
	for first < end {
		if buf.used > 60 || buf.mode >= Split12 && buf.used >= 8 {
			buf.drain(61)
		}
		next := min(first+192, end)
		// emitOutside adds first to each slot, so offsets remain
		// relative to the segment even across a dense interval.
		buf.used += emitOutside(buf.input[buf.used:], row, nil, first, next)
		first = next
	}
}

// Consume sizing hints only while writing the stream. An active
// reverse mask is used only where it increases the prefix count.
func (buf *frameBuffer) startSplit(sizing *sparseEncoding, word *uint32, row []int8) *slotMask {
	if buf.mode < Split12 {
		return nil
	}
	if buf.mode >= DirectAll {
		*word = sizing.choose(*word)
	}
	var right *slotMask
	if *word&rearrange != 0 {
		*word &^= rearrange
		right = buf.rightMask(row)
	}
	if buf.mode >= Raw8 {
		*word = buf.beginRaw(*word)
	} else {
		buf.beginOctets(*word)
	}
	return right
}

func (a *Patch4) writeFrameStream(src []int8, segments int, sizing *sparseEncoding) {
	mode := sizing.mode
	out := frameBuffer{out: a.sparse, mode: mode}
	ext, dense := a.outside, a.dense
	for i := range a.m {
		row := src[i*a.k : (i+1)*a.k]
		for h, d := range a.desc[i*segments : (i+1)*segments] {
			if d == 0 {
				continue
			}
			part, _ := a.segment(row, h)
			width := naturalSlots(len(part))
			if d&denseFlag == 0 {
				if right := out.startSplit(sizing, &a.desc[i*segments+h], part); right != nil {
					out.writeRight(part, right)
				} else {
					out.gap(part, 0, width)
					out.drain(1)
				}
				continue
			}
			mixed := d&mixedFlag != 0
			var right *slotMask
			if mixed {
				right = out.startSplit(sizing, &ext[0], part)
				ext = ext[1:]
			}
			prev, first := 0, int((d&positionMask)>>16)
			for {
				if mixed && right == nil {
					out.gap(part, prev, first)
				}
				n := int(uint16(d)) + int(d&1)
				prev = first + n
				if right != nil {
					excludeDense(right, first, prev)
				}
				copy(dense[:2*n], part[2*first:min(2*prev, len(part))])
				dense = dense[2*n:]
				if d&1 == 0 {
					break
				}
				d, ext = ext[0], ext[1:]
				first = prev + int(d>>panelPairShift)
			}
			if right != nil {
				out.writeRight(part, right)
			} else if mixed {
				out.gap(part, prev, width)
				out.drain(1)
			}
		}
	}
	if len(out.out)+out.used+len(ext)+len(dense)+sizing.quota[0]+sizing.quota[1] != 0 {
		panic("blockdot: unfinished frame stream")
	}
}
