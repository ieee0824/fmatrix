//go:build armprobe || chainbench

package blockdot

// Spacing4 keeps the natural LocalChain masks, dense intervals and weights.
// Within one row segment the sparse stream has four regions: ordinary
// short octets, wide short octets, absolute octets and at most seven words.
// Only wide octets consult the matrix-local table of high nibbles.
type Spacing4 struct {
	p     *Patch4
	high  []uint32
	stats SpacingStats
}

const (
	SpacingControl = iota // same maximum groups as RightPaired8
	Spacing390            // all spans up to 390, at most 792 high patterns
	Spacing1030           // up to 1030 if a 1024-entry book suffices
	SpacingMin            // minimum total bytes of the three, tie by fewer lookups
)

// The reported group count includes both the simple and the wide groups.
// See docs/SPACING_CODE.md for the exact scope of the optimality statement.
type SpacingStats struct {
	Records, Octets, Groups, Wide, Patterns int
	Mode                                    int
	Overflow                                bool
}

func (q *Spacing4) Bytes() int { return q.p.Bytes() + 4*len(q.high) }
func (q *Spacing4) WorkLen4() int {
	if q.p.stride == 0 {
		return 0
	}
	return (q.p.k + 3) &^ 3
}
func (q *Spacing4) Stats() SpacingStats { return q.stats }

// Sorted nonnegative slack z[j] = u[j]-u[0]-j. Seven 6-bit lows share
// 64 bits with a 12-bit anchor and a 10-bit index of the packed highs.
func spacingHigh(x []uint32) uint32 {
	_ = x[7]
	a := x[0] >> 20
	var code uint32
	for j := 1; j < 8; j++ {
		z := (x[j] >> 20) - a - uint32(j)
		code |= (z >> 6) << (4 * (j - 1))
	}
	return code
}

// Open addressing with exact equality. This 8 KiB directory is just
// preparation scratch. Only the used high words belong to the plan.
type spacingBook struct {
	index   [2048]uint16
	entries [1024]uint32
}

func (b *spacingBook) intern(v uint32, n *int) int {
	i := int((v * 0x9e3779b1) >> 21)
	for {
		j := int(b.index[i]) - 1
		if j < 0 {
			if *n == len(b.entries) {
				return -1
			}
			j = *n
			b.entries[j] = v
			b.index[i] = uint16(j + 1)
			*n++
			return j
		}
		if b.entries[j] == v {
			return j
		}
		i = (i + 1) & 2047
	}
}

// The first and last words both end at a field boundary. The upper
// two bits of id are in word 0, the lower eight in word 5.
func putSpacing(out []uint32, x []uint32, id int) []uint32 {
	_ = x[7]
	_ = out[5]
	a := x[0] >> 20
	lo := func(j int) uint32 { return ((x[j] >> 20) - a - uint32(j)) & 63 }
	out[0] = a<<20 | lo(1)<<14 | lo(2)<<8 | lo(3)<<2 | uint32(id>>8)
	for i := range 4 {
		out[i+1] = frameWeights(x[2*i], x[2*i+1])
	}
	out[5] = uint32(id)<<24 | lo(4) | lo(5)<<6 | lo(6)<<12 | lo(7)<<18
	return out[6:]
}

type spacingChoice struct{ regular, wide int }

// A span-only window admits the earliest finishing feasible octet.
// If it does not improve the old unrestricted count, keep the old
// partition so that no extra dictionary lookup is required.
func chooseSpacing(x []uint32, span uint32) spacingChoice {
	var pick spacingChoice
	if span != 0 {
		for z := x; len(z) >= 8; {
			if (z[7]>>20)-(z[0]>>20) > span {
				z = z[1:]
				continue
			}
			if canBase(z[0]>>20, z[1]>>20, z[3]>>20, z[7]>>20) {
				pick.regular++
			} else {
				pick.wide++
			}
			z = z[8:]
		}
		if pick.wide == 0 {
			return pick
		}
	}
	var q rightSlots
	old := 0
	for i := len(x) - 1; i >= 0; i-- {
		if q.take(x[i]>>20, nil) {
			old++
		}
	}
	if old >= pick.regular+pick.wide {
		return spacingChoice{regular: old}
	}
	return pick
}

func scanSpacing(p *Patch4, span uint32, mode int, book *spacingBook) SpacingStats {
	stats := SpacingStats{Records: len(p.sparse), Mode: mode}
	raw, extra := p.sparse, p.outside
	for _, d := range p.desc {
		n, next := nextCount(d, extra)
		x := raw[:n]
		raw, extra = raw[n:], next
		c := chooseSpacing(x, span)
		stats.Octets += n / 8
		stats.Groups += c.regular + c.wide
		stats.Wide += c.wide
		if c.wide == 0 {
			continue
		}
		for len(x) >= 8 {
			if (x[7]>>20)-(x[0]>>20) > span {
				x = x[1:]
				continue
			}
			if !canBase(x[0]>>20, x[1]>>20, x[3]>>20, x[7]>>20) {
				if book.intern(spacingHigh(x), &stats.Patterns) < 0 {
					stats.Overflow = true
					return stats
				}
			}
			x = x[8:]
		}
	}
	return stats
}

func spacingPayload(x []uint32, row []int8, out []uint32, c spacingChoice, span uint32, book *spacingBook, used *int) {
	regular := out[:6*c.regular]
	wide := out[len(regular) : len(regular)+6*c.wide]
	rest := out[len(regular)+len(wide):]
	if c.wide == 0 {
		var mask slotMask
		for _, w := range x {
			u := w >> 20
			mask[u>>5] |= 1 << (u & 31)
		}
		buf := frameBuffer{fast: regular, out: rest, mode: RightPaired8}
		buf.writeRight(row, &mask)
		return
	}
	var tail [8]uint32
	n := 0
	for len(x) > 0 {
		if len(x) < 8 || (x[7]>>20)-(x[0]>>20) > span {
			tail[n] = x[0]
			n++
			if n == 8 {
				rest = putOctet(rest, tail[:], false)
				n = 0
			}
			x = x[1:]
			continue
		}
		if canBase(x[0]>>20, x[1]>>20, x[3]>>20, x[7]>>20) {
			regular = putShort(regular, x, RightPaired8)
		} else {
			id := book.intern(spacingHigh(x), used)
			if id < 0 {
				panic("blockdot: inconsistent spacing book")
			}
			wide = putSpacing(wide, x, id)
		}
		x = x[8:]
	}
	if len(regular)+len(wide) != 0 || len(rest) != n {
		panic("blockdot: inconsistent spacing size")
	}
	copy(rest, tail[:n])
}

func spacingSpan(mode int) uint32 { return [...]uint32{0, 390, 1030}[mode] }

// PackSpacing4 builds a research plan on exactly the same row intervals
// as the existing control. A table overflow in the experimental long
// mode selects the guaranteed 390 window, never a truncated index.
func PackSpacing4(src []int8, m, k, mode int) (*Spacing4, error) {
	if mode < SpacingControl || mode > SpacingMin {
		return nil, ErrShape
	}
	p, err := PackChain4(src, m, k, false, false)
	if err != nil {
		return nil, err
	}
	q := &Spacing4{p: p}
	if p.stride == 0 {
		return q, nil
	}
	var book spacingBook
	var stats SpacingStats
	overflow := false
	if mode == SpacingMin {
		for i := SpacingControl; i <= Spacing1030; i++ {
			clear(book.index[:])
			trial := scanSpacing(p, spacingSpan(i), i, &book)
			if trial.Overflow {
				overflow = true
				continue
			}
			gain, best := trial.Groups-trial.Patterns, stats.Groups-stats.Patterns
			if i == SpacingControl || gain > best || gain == best && trial.Wide < stats.Wide {
				stats = trial
			}
		}
		mode = stats.Mode
	} else {
		stats = scanSpacing(p, spacingSpan(mode), mode, &book)
		if stats.Overflow {
			overflow = true
			mode = Spacing390
			clear(book.index[:])
			stats = scanSpacing(p, spacingSpan(mode), mode, &book)
		}
	}
	if stats.Overflow {
		panic("blockdot: impossible spacing overflow")
	}
	clear(book.index[:])
	stats.Overflow = overflow
	q.stats = stats
	raw, extra := p.sparse, p.outside
	p.sparse = make([]uint32, len(raw)-stats.Octets-stats.Groups)
	out, used := p.sparse, 0
	span, segments := spacingSpan(mode), len(p.desc)/m
	for i, d := range p.desc {
		n, next := nextCount(d, extra)
		if n != 0 {
			x := raw[:n]
			c := chooseSpacing(x, span)
			g := c.regular + c.wide
			loose := n - 8*g
			if c.wide > 57 || loose > 116 {
				panic("blockdot: spacing descriptor bound")
			}
			tag := uint32(c.regular)<<16 | uint32(c.wide)<<8 | uint32(loose)
			if d&denseFlag != 0 {
				extra[0] = tag
			} else {
				p.desc[i] = tag
			}
			size := n - n/8 - g
			row, _ := p.segment(src[(i/segments)*k:][:k], i%segments)
			spacingPayload(x, row, out[:size], c, span, &book, &used)
			raw, out = raw[n:], out[size:]
		}
		extra = next
	}
	if len(raw)+len(out)+len(extra) != 0 || used != stats.Patterns {
		panic("blockdot: inconsistent spacing plan")
	}
	q.high = make([]uint32, used)
	copy(q.high, book.entries[:used])
	return q, nil
}
