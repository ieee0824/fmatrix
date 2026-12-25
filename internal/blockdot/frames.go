//go:build armprobe || chainbench

package blockdot

// In every nonempty segment a record with a 12-bit absolute slot
// consumes itself and t following 4-record groups. Its free 4 bits
// hold t. The groups carry independent offsets relative to that slot.
const (
	FrameFour  = Index12 + 1
	FrameEight = FrameFour + 1
)

// Use the longest legal first frame. If two prefixes have the same
// number of leaders, their endpoints agree mod 4. Within one such
// residue class the furthest reachable end never moves backwards.
// Thus this scan minimizes the number of leaders (see docs/FRAMES.md).
func frameGroups(src []uint32) int {
	if len(src) < 5 {
		return 0
	}
	base := src[0] >> 20
	n := min(15, (len(src)-1)/4)
	i := 0
	for i < n && (src[4*(i+1)]>>20)-base <= 255 {
		i++
	}
	return i
}

func frameSavings(src []uint32) int {
	saved := 0
	for len(src) > 0 {
		g := frameGroups(src)
		saved += g
		src = src[1+4*g:]
	}
	return saved
}

// Byte layout x0, x1, y0, y1 lets ARMv6 select the two signed
// pairs with SXTB16 and its 8-bit rotate. On arm64 ZIP1 on bytes,
// instead of halfwords, transposes the corresponding right rows.
func frameWeights(x, y uint32) uint32 {
	return x&255 | (y&255)<<8 | (x&0xff00)<<8 | (y&0xff00)<<16
}

func writeFrames(dst, src []uint32) int {
	at := 0
	for len(src) > 0 {
		g := frameGroups(src)
		dst[at] = src[0] | uint32(g)<<16
		base := src[0] >> 20
		src = src[1:]
		at++
		for range g {
			a, b, c, d := src[0], src[1], src[2], src[3]
			dst[at] = ((a >> 20) - base) | ((b>>20)-base)<<8 | ((c>>20)-base)<<16 | ((d>>20)-base)<<24
			dst[at+1] = frameWeights(a, b)
			dst[at+2] = frameWeights(c, d)
			src = src[4:]
			at += 3
		}
	}
	return at
}

// Descriptors keep the original number of logical records. Their
// extensions and the dense stream are shared with the other formats.
// Like Index12 this experimental encoder first materializes Words8.
// Both arrays are charged in the preparation measurement.
func packFrames(p *Patch4) int {
	in, extra := p.sparse, p.outside
	saved := 0
	for _, d := range p.desc {
		n, rest := nextCount(d, extra)
		saved += frameSavings(in[:n])
		in, extra = in[n:], rest
	}
	if len(in)+len(extra) != 0 {
		panic("blockdot: frame count")
	}
	if saved == 0 {
		return 0
	} // all leaders, tags are already zero
	dst := make([]uint32, len(p.sparse)-saved)
	in, extra = p.sparse, p.outside
	at := 0
	for _, d := range p.desc {
		n, rest := nextCount(d, extra)
		at += writeFrames(dst[at:], in[:n])
		in, extra = in[n:], rest
	}
	if at != len(dst) {
		panic("blockdot: frame size")
	}
	p.sparse = dst
	return saved
}

// FrameCounts is probe metadata, reconstructed outside timed regions.
// The nonempty section and raw quartet counts also describe Words8.
func (q *Octets4) FrameCounts() (sections, quartets, active, doubles int) {
	in, extra := q.p.sparse, q.p.outside
	for _, d := range q.p.desc {
		n, rest := nextCount(d, extra)
		extra = rest
		if n == 0 {
			continue
		}
		sections++
		quartets += n / 4
		if q.mode < FrameFour {
			continue
		}
		for n > 0 {
			g := int(in[0] >> 16 & 15)
			if g > 0 {
				active++
			}
			doubles += g / 2
			in = in[1+3*g:]
			n -= 1 + 4*g
		}
		if n != 0 {
			panic("blockdot: frame crossed segment")
		}
	}
	if q.mode >= FrameFour && len(in) != 0 {
		panic("blockdot: excess frame data")
	}
	return
}
