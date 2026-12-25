//go:build armprobe || chainbench

package blockdot

// InlineSpacing4 uses the same 24-byte coefficient layout and dense
// intervals as Spacing4, but no dictionary or dependent index load.
type InlineSpacing4 struct {
	p     *Patch4
	stats InlineSpacingStats
}

// Groups includes Long, which counts the segments that earned an
// extra 24-byte group by borrowing bits from their count word.
type InlineSpacingStats struct {
	Records, Octets, Groups, Long int
}

func (q *InlineSpacing4) Bytes() int                { return q.p.Bytes() }
func (q *InlineSpacing4) Stats() InlineSpacingStats { return q.stats }
func (q *InlineSpacing4) WorkLen4() int {
	if q.p.stride == 0 {
		return 0
	}
	return (q.p.k + 3) &^ 3
}

const (
	// z[j] = u[j]-u[0]-j is nondecreasing. Seven low values and
	// one transition point represent all seven high bits exactly.
	inlineSpan     = 7 + (1 << 8) - 1
	inlineLongSpan = 7 + (1 << 10) - 1
	// At most seven unused records per bin of span inlineSpan.
	inlineLeftLimit = 7 * ((sliceSlots + inlineSpan) / (inlineSpan + 1))
)

func inlineFits(x []uint32) bool {
	return (x[7]>>20)-(x[0]>>20) <= inlineSpan
}

// Find the maximum number of ordinary groups and optionally one more
// long group. The two greedy scans leave equally many unused slots.
// If their positions in increasing order are L and R, a long group
// can be added iff some R[i+7] <= L[i]+inlineLongSpan. This does not
// require either greedy schedule on its own to leave a valid octet.
// See docs/SPACING_CODE.md for the two-sided replacement proof.
func chooseInlineSpacing(x []uint32, allowLong bool) (regular, start int) {
	var left [inlineLeftLimit]uint16
	r := 0
	for z := x; len(z) > 0; {
		if len(z) >= 8 && inlineFits(z) {
			regular++
			z = z[8:]
		} else {
			left[r] = uint16(z[0] >> 20)
			r++
			z = z[1:]
		}
	}
	if allowLong {
		for r >= 8 {
			n := len(x)
			if n >= 8 && inlineFits(x[n-8:]) {
				x = x[:n-8]
				continue
			}
			a := int(left[r-8])
			if int(x[n-1]>>20) <= a+inlineLongSpan {
				return regular, a
			}
			x = x[:n-1]
			r--
		}
	}
	return regular, -1
}

// The split low field for the ordinary form is z[3]. For the long
// form it is z[6]. Return the 14 extra bits in descriptor position.
func putInlineSpacing(out, x []uint32, long bool) uint32 {
	_ = x[7]
	_ = out[5]
	for i := range 4 {
		out[1+i] = frameWeights(x[2*i], x[2*i+1])
	}
	a := x[0] >> 20
	mask := uint32(127)
	if long {
		mask = 511
	}
	var lo [8]uint32
	var cut uint32
	for j := 1; j <= 7; j++ {
		z := (x[j] >> 20) - a - uint32(j)
		if z <= mask {
			cut++
		}
		lo[j] = z & mask
	}
	if !long {
		out[0] = a<<20 | cut<<17 | lo[1]<<10 | lo[2]<<3 | lo[3]>>4
		out[5] = lo[3]&15 | lo[4]<<4 | lo[5]<<11 | lo[6]<<18 | lo[7]<<25
		return 0
	}
	out[0] = a<<20 | lo[1]<<11 | lo[2]<<2 | lo[6]&3
	out[5] = lo[3] | lo[4]<<9 | lo[5]<<18 | (lo[6]>>2)<<27
	return cut<<27 | lo[7]<<18 | (lo[6]>>7)<<16
}

// Match from the right while the current largest record is outside
// the desired interval. The entire remaining prefix is matched from
// the left. This keeps both extrema and permits the long group to
// contain slots surrounding one or more complete ordinary groups.
func inlineSpacingPayload(out, x []uint32, regular, start int) uint32 {
	count := len(x) - 8*regular
	tag := uint32(regular)<<16 | uint32(count)<<7
	short, rest := out[:regular*6], out[regular*6:]
	var wide []uint32
	var reserved, tail [8]uint32
	n, r := 0, 0
	emit := func(v uint32) {
		tail[r] = v
		r++
		if r == 8 {
			rest = putOctet(rest, tail[:], false)
			r = 0
		}
	}
	if start >= 0 {
		if count < 8 || regular > 511 {
			panic("blockdot: inline long group bound")
		}
		tag = uint32(regular)<<7 | uint32(count-8+1)
		wide, rest = rest[:6], rest[6:]
		for len(x) > 0 && int(x[len(x)-1]>>20) > start+inlineLongSpan {
			end := len(x)
			if end >= 8 && inlineFits(x[end-8:]) {
				last := len(short) - 6
				putInlineSpacing(short[last:], x[end-8:], false)
				x, short = x[:end-8], short[:last]
			} else {
				emit(x[end-1])
				x = x[:end-1]
			}
		}
	}
	for len(x) > 0 {
		if len(x) >= 8 && inlineFits(x) {
			putInlineSpacing(short, x, false)
			short, x = short[6:], x[8:]
			continue
		}
		if start >= 0 && n < 8 && int(x[0]>>20) >= start {
			reserved[n] = x[0]
			n++
		} else {
			emit(x[0])
		}
		x = x[1:]
	}
	if start >= 0 {
		if n != 8 {
			panic("blockdot: missing inline reservation")
		}
		tag |= putInlineSpacing(wide, reserved[:], true)
	}
	if count > inlineLeftLimit || len(short) != 0 || len(rest) != r || tag&(denseFlag|mixedFlag) != 0 {
		panic("blockdot: inconsistent inline spacing payload")
	}
	copy(rest, tail[:r])
	return tag
}

// PackSpacingInline4 uses a span of 262 for every regular group.
// With allowLong, each row segment may also use one group of span
// at most 1030 at no additional storage cost.
func PackSpacingInline4(src []int8, m, k int, allowLong bool) (*InlineSpacing4, error) {
	p, err := PackChain4(src, m, k, false, false)
	if err != nil {
		return nil, err
	}
	q := &InlineSpacing4{p: p}
	if p.stride == 0 {
		return q, nil
	}
	raw, extra := p.sparse, p.outside
	q.stats.Records = len(raw)
	for _, d := range p.desc {
		n, next := nextCount(d, extra)
		if n >= 8 {
			g, a := chooseInlineSpacing(raw[:n], allowLong)
			q.stats.Octets += n / 8
			q.stats.Groups += g
			if a >= 0 {
				q.stats.Groups++
				q.stats.Long++
			}
		}
		raw, extra = raw[n:], next
	}
	raw, extra = p.sparse, p.outside
	p.sparse = make([]uint32, len(raw)-q.stats.Octets-q.stats.Groups)
	out := p.sparse
	for i, d := range p.desc {
		n, next := nextCount(d, extra)
		if n != 0 {
			g, a := chooseInlineSpacing(raw[:n], allowLong)
			size := n - n/8 - g
			if a >= 0 {
				size--
			}
			tag := inlineSpacingPayload(out[:size], raw[:n], g, a)
			if d&denseFlag != 0 {
				extra[0] = tag
			} else {
				p.desc[i] = tag
			}
			raw, out = raw[n:], out[size:]
		}
		extra = next
	}
	if len(raw)+len(out)+len(extra) != 0 {
		panic("blockdot: inconsistent inline spacing plan")
	}
	return q, nil
}
