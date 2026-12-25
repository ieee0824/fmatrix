//go:build armprobe || chainbench

package blockdot

// Only the final, already sized coefficient streams are allocated.
// With no quartets the ordinary stream is already the right encoding.
func prepareFrameStream(src []int8, m, k, mode int) (*Octets4, error) {
	groups := 0
	p, err := allocateChain4(src, m, k, false, false, nil, &groups)
	if err != nil {
		return nil, err
	}
	if p.stride != 0 {
		segments := len(p.desc) / p.m
		if groups == 0 {
			p.writeChain(src, segments)
		} else {
			p.writeFrameStream(src, segments)
		}
	}
	return &Octets4{p: p, mode: mode, records: len(p.sparse) + groups, groups: groups}, nil
}

// A maximum of 60 unresolved records precedes each append of at most
// 192 records. The fixed buffer is independent of the matrix dimensions.
type frameBuffer struct {
	input [256]uint32
	used  int
	out   []uint32
}

func (buf *frameBuffer) drain(threshold int) {
	n, rest := drainFrames(buf.out, buf.input[:buf.used], threshold)
	buf.out = buf.out[n:]
	buf.used = copy(buf.input[:], rest)
}

func (buf *frameBuffer) gap(row []int8, first, end int) {
	for first < end {
		if buf.used > 60 {
			buf.drain(61)
		}
		next := min(first+192, end)
		// emitOutside adds first to each slot, so offsets remain
		// relative to the segment even across a dense interval.
		buf.used += emitOutside(buf.input[buf.used:], row, nil, first, next)
		first = next
	}
}

func (a *Patch4) writeFrameStream(src []int8, segments int) {
	out := frameBuffer{out: a.sparse}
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
				out.gap(part, 0, width)
				out.drain(1)
				continue
			}
			mixed := d&mixedFlag != 0
			if mixed {
				ext = ext[1:]
			}
			prev, first := 0, int((d&positionMask)>>16)
			for {
				if mixed {
					out.gap(part, prev, first)
				}
				n := int(uint16(d)) + int(d&1)
				prev = first + n
				copy(dense[:2*n], part[2*first:min(2*prev, len(part))])
				dense = dense[2*n:]
				if d&1 == 0 {
					break
				}
				d, ext = ext[0], ext[1:]
				first = prev + int(d>>panelPairShift)
			}
			if mixed {
				out.gap(part, prev, width)
				out.drain(1)
			}
		}
	}
	if len(out.out)+out.used+len(ext)+len(dense) != 0 {
		panic("blockdot: unfinished frame stream")
	}
}
