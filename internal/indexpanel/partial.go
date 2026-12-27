//go:build !armprobe || partialprobe

package indexpanel

// PartialMode chooses a pair of lookup schemes, one per 64 columns.
// Counts are for 128 columns. A shorter final group drops missing bits.
type PartialMode uint8

const (
	PartialFull16  PartialMode = iota // 16 x 8-bit addresses
	PartialHalf15                     // 8 full tables and 7 tables shared by complements
	PartialHalf14                     // 14 signed table reads
	PartialMixed16                    // 8 full and 8 signed, 24 KiB
	PartialMixed15                    // 15 signed, 24 KiB
	PartialHalf16                     // 16 signed, 16 KiB
	PartialFull32                     // 32 x 4-bit addresses
)

type PartialPlan struct {
	m, k int
	mode PartialMode
	rows []byte
}

type partialGroup struct {
	col, width, field, sign, base int
}

type partialLayout struct {
	parts      [32]partialGroup
	n, entries int
}

const (
	partialByte = iota
	partialSeven
	partialEight
	partialFour
)

// Within each word the low bits contain the signs. The remaining
// bits hold the representative addresses, in order. No per-row
// selector, auxiliary permutation or destination reads are needed.
func partialGroups(k int, mode PartialMode) (g partialLayout) {
	shape := [...][2]int{
		{partialByte, partialByte}, {partialByte, partialSeven}, {partialSeven, partialSeven},
		{partialByte, partialEight}, {partialSeven, partialEight}, {partialEight, partialEight},
		{partialFour, partialFour},
	}[mode]
	for side, form := range shape {
		col, last := 64*side, min(k, 64*side+64)
		if col >= last {
			break
		}
		signed := form == partialSeven || form == partialEight
		width := 8
		if form == partialFour {
			width = 4
		}
		if form == partialSeven {
			width = 9
		}
		first := g.n
		for col < last {
			d := width
			if form == partialSeven && first == g.n {
				d++
			}
			d = min(d, last-col)
			g.parts[g.n] = partialGroup{col: col, width: d, sign: -1}
			if signed {
				g.parts[g.n].sign = g.n - first
				g.parts[g.n].width--
			}
			g.n++
			col += d
		}
		field := 0
		if signed {
			field = g.n - first
		}
		for t := first; t < g.n; t++ {
			p := &g.parts[t]
			p.field, p.base = field, g.entries
			field += p.width
			g.entries += 1 << p.width
		}
	}
	return
}

func PackPartial(a []int8, m, k int, mode PartialMode) (*PartialPlan, error) {
	if k < 1 || k > 128 || m < 1 || m > int(^uint(0)>>1)/32 || m > len(a)/k || len(a) != m*k || mode > PartialFull32 {
		return nil, ErrShape
	}
	stride := (k + 7) / 8
	p := &PartialPlan{m, k, mode, make([]byte, m*stride)}
	g := partialGroups(k, mode)
	for i := range m {
		var raw [2]uint64
		for j, v := range a[i*k : (i+1)*k] {
			if uint8(v) > 1 {
				return nil, ErrShape
			}
			raw[j>>6] |= uint64(v) << (j & 63)
		}
		words := raw
		if mode != PartialFull16 && mode != PartialFull32 {
			words = [2]uint64{}
			for _, q := range g.parts[:g.n] {
				side := q.col >> 6
				v := raw[side] >> (q.col & 63)
				if q.sign >= 0 {
					sign := (v >> q.width) & 1
					words[side] |= sign << q.sign
					v ^= 0 - sign
				}
				words[side] |= (v & ((1 << q.width) - 1)) << q.field
			}
		}
		for j := range stride {
			p.rows[i*stride+j] = byte(words[j>>3] >> ((j & 7) * 8))
		}
	}
	return p, nil
}

func (p *PartialPlan) Bytes() int    { return len(p.rows) }
func (p *PartialPlan) WorkLen4() int { return 2 * partialGroups(p.k, p.mode).entries }

func partialNeg(v uint64) uint64 {
	return roundAdd(^v, 0x0001000100010001, false)
}

// Signed tables hold 2*S-T, where T includes the bit excluded from
// the address. Unsigned tables use S for plain products, 2*S in a
// mixed product. Add the signed groups' joint T once before halving.
func (p *PartialPlan) build(b []int8, w []uint32, g *partialLayout, portable bool) uint64 {
	plain := p.mode == PartialFull16 || p.mode == PartialFull32
	var total uint64
	// Visit signed groups before ordinary ones. When there is an
	// ordinary group, its first table carries the total for free.
	for i := g.n - 1; i >= 0; i-- {
		part := g.parts[i]
		var seed uint64
		var delta [9]uint64
		if part.sign >= 0 {
			seed = codeInput(b, part.col+part.width, false)
		}
		for j := range part.width {
			d := codeInput(b, part.col+j, false)
			if part.sign >= 0 {
				seed = roundAdd(seed, d, false)
			}
			if !plain {
				d = roundAdd(d, d, false)
			}
			delta[j] = d
		}
		if part.sign >= 0 {
			total = roundAdd(total, seed, false)
			seed = partialNeg(seed)
		}
		if i == 0 && part.sign < 0 {
			seed, total = total, 0
		}
		z := w[2*part.base:]
		if portable || part.width < 2 || !partialBlock(z, seed, &delta[0], part.width) {
			roundBlockGo(z, seed, delta[:part.width], false)
		}
	}
	return total
}

func (p *PartialPlan) scanGo(dst []int32, w []uint32, g *partialLayout, total uint64) {
	stride := (p.k + 7) / 8
	for i := range p.m {
		var src [2]uint64
		for j, b := range p.rows[i*stride : (i+1)*stride] {
			src[j>>3] |= uint64(b) << ((j & 7) * 8)
		}
		v := total
		for _, part := range g.parts[:g.n] {
			x := src[part.col>>6]
			id := int(x>>part.field) & ((1 << part.width) - 1)
			y := roundEntry(w, part.base+id)
			if part.sign >= 0 && (x>>part.sign)&1 != 0 {
				y = partialNeg(y)
			}
			v = roundAdd(v, y, false)
		}
		out := (*[4]int32)(dst[i*4:])
		for j := range out {
			r := int32(int16(v >> (j * 16)))
			if p.mode != PartialFull16 && p.mode != PartialFull32 {
				r >>= 1
			}
			out[j] = r
		}
	}
}

func (p *PartialPlan) Mul4(dst []int32, b []int8, w []uint32) error {
	return p.partialMul(dst, b, w, false, false)
}

// MulGo4 keeps both the table builder and the scan portable.
func (p *PartialPlan) MulGo4(dst []int32, b []int8, w []uint32) error {
	return p.partialMul(dst, b, w, true, false)
}

// MulLegacy4 keeps the original byte-table scan with the new builder.
func (p *PartialPlan) MulLegacy4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.mode != PartialFull16 {
		return ErrShape
	}
	return p.partialMul(dst, b, w, false, true)
}

func (p *PartialPlan) partialMul(dst []int32, b []int8, w []uint32, portable, legacy bool) error {
	if p == nil || len(p.rows) == 0 || len(dst) != 4*p.m || len(b) != 4*p.k {
		return ErrShape
	}
	g := partialGroups(p.k, p.mode)
	if len(w) < 2*g.entries {
		return ErrShape
	}
	total := p.build(b, w, &g, portable)
	if !portable && p.k == 128 {
		if legacy || p.mode == PartialFull32 {
			width := 8
			if p.mode == PartialFull32 {
				width = 4
			}
			if cutLUTNative(dst, w, p.rows, width) {
				return nil
			}
		} else if partialNative(dst, p.rows, w, total, p.mode) {
			return nil
		}
	}
	p.scanGo(dst, w, &g, total)
	return nil
}
