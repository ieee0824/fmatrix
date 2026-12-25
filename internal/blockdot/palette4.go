//go:build chainbench || armprobe

package blockdot

import "math"

// Palette4 holds the most frequent value of a row section implicitly.
// Every other value owns either a byte list of positions or a bit mask.
// The 256-column bound serves two purposes: a slot fits in one byte and
// even 256 biased input bytes add up without a carry into the next lane.
type Palette4 struct {
	m, k, words int
	flags       []byte
	code        []uint16
	data        []byte
	raw         []int8
}

const (
	paletteSection = 256
	// General sections store a group count in the high byte, then the
	// signed pivot in the low byte. Even the cheapest 247-group section
	// would need 494 header bytes, so these high bytes are available.
	palUnit  = 247
	palSkip  = 253
	palList  = 254
	palRaw   = 255
	palTable = 1
	palTotal = 2
)

// Unit alphabets {0,1}, {0,-1}, {-1,+1} require no class header.
// The low byte then contains the cardinality of the smaller class.
var palPairs = [...][2]int8{{0, 1}, {1, 0}, {0, -1}, {-1, 0}, {1, -1}, {-1, 1}}

func (p *Palette4) Bytes() int    { return len(p.raw) + len(p.flags) + 2*len(p.code) + len(p.data) }
func (p *Palette4) WorkLen4() int { return p.words }

// A fixed amount of temporary storage suffices even for k>65536.
type palBuilder struct {
	hist         [256]uint16
	symbols      [256]byte
	at           [256]uint16
	codes, bytes int
	nonempty     bool
}

// Choose the min-byte representation for a nonempty row section.
// All candidates use one leading uint16. Among equal-size palettes the
// mode minimizes the number of positions read from the partial table.
func (q *palBuilder) choose(row []int8) (tag uint16, symbols []byte, body int) {
	zeros := len(row)
	symbols = q.symbols[:0]
	for _, x := range row {
		if x == 0 {
			continue
		}
		zeros--
		u := uint8(x)
		if q.hist[u] == 0 {
			symbols = append(symbols, u)
		}
		q.hist[u]++
	}
	if len(symbols) == 0 {
		return palSkip << 8, nil, 0
	}
	if zeros > 0 {
		q.hist[0] = uint16(zeros)
		symbols = append(symbols, 0)
	}
	width := (len(row) + 7) / 8
	pivot := symbols[0]
	cost := 0
	for _, v := range symbols {
		n := q.hist[v]
		cost += min(int(n), width)
		if n > q.hist[pivot] || n == q.hist[pivot] && v < pivot {
			pivot = v
		}
	}
	groups := len(symbols) - 1
	cost -= min(int(q.hist[pivot]), width)
	mode := groups
	lo := pivot
	if groups == 1 {
		other := symbols[0] ^ symbols[1] ^ pivot
		for i, pr := range palPairs {
			if uint8(pr[0]) == pivot && uint8(pr[1]) == other {
				mode, lo = palUnit+i, uint8(q.hist[other])
				break
			}
		}
	}
	extra := 0
	if mode == groups {
		extra = 2 * groups
	}
	nz := len(row) - zeros
	if cost+extra > min(2*nz, len(row)) {
		if 2*nz < len(row) {
			return palList<<8 | uint16(nz-1), symbols, 2 * nz
		}
		return palRaw << 8, symbols, len(row)
	}
	return uint16(mode)<<8 | uint16(lo), symbols, cost
}

func (q *palBuilder) put(p *Palette4, v uint16) {
	if p.code != nil {
		p.code[q.codes] = v
	}
	q.codes++
}

// Positions are written in one pass over the section, independent of
// the number of groups. Empty masks start from zeroed fresh storage.
func (q *palBuilder) emit(p *Palette4, row []int8, tag uint16, syms []byte, size int) byte {
	q.put(p, tag)
	mode := int(tag >> 8)
	start := q.bytes
	q.bytes += size
	if mode == palRaw || mode == palList {
		if p.data != nil {
			for j, x := range row {
				if mode == palList {
					if x == 0 {
						continue
					}
					p.data[start] = byte(j)
					start++
				}
				p.data[start] = byte(x)
				start++
			}
		}
		return 0
	}
	pivot := byte(tag)
	if mode >= palUnit {
		pivot = uint8(palPairs[mode-palUnit][0])
	}
	var flags byte
	if pivot != 0 {
		flags |= palTotal
	}
	if len(syms) == 1 {
		return flags
	}
	flags |= palTable
	width := (len(row) + 7) / 8
	offset := 0
	for _, v := range syms {
		if v == pivot {
			continue
		}
		if mode < palUnit {
			q.put(p, uint16(v)<<8|q.hist[v])
		}
		q.at[v] = uint16(offset)
		offset += min(int(q.hist[v]), width)
	}
	if p.data != nil {
		body := p.data[start:q.bytes]
		for j, x := range row {
			v := uint8(x)
			if v == pivot {
				continue
			}
			n := int(q.at[v])
			if int(q.hist[v]) < width {
				body[n] = byte(j)
				q.at[v]++
			} else {
				body[n+j/8] |= 1 << uint(j&7)
			}
		}
	}
	return flags
}

func (q *palBuilder) pass(p *Palette4, src []int8) {
	q.codes, q.bytes = 0, 0
	for lo := 0; lo < p.k; lo += paletteSection {
		width := min(paletteSection, p.k-lo)
		var flags byte
		skip := 0
		for i := range p.m {
			row := src[i*p.k+lo:][:width]
			tag, syms, size := q.choose(row)
			if len(syms) == 0 {
				skip++
				if skip == 256 {
					q.put(p, palSkip<<8|255)
					skip = 0
				}
				continue
			}
			q.nonempty = true
			if skip != 0 {
				q.put(p, palSkip<<8|uint16(skip-1))
				skip = 0
			}
			flags |= q.emit(p, row, tag, syms, size)
			for _, v := range syms {
				q.hist[v] = 0
			}
		}
		if skip != 0 {
			q.put(p, palSkip<<8|uint16(skip-1))
		}
		if flags&palTable != 0 {
			p.words = max(p.words, 2*width)
		}
		if p.flags != nil {
			p.flags[lo/paletteSection] = flags
		}
	}
}

// PackPalette4 copies a signed m-by-k matrix. The two passes keep no
// input-sized temporary buffers. A raw dense fallback caps the payload
// at m*k bytes; allocation overhead and the plan object are excluded.
func PackPalette4(src []int8, m, k int) (*Palette4, error) {
	if !panelShape(m, k) || k > math.MaxInt32/(128*128) || len(src)/k != m || len(src)%k != 0 {
		return nil, ErrShape
	}
	p := &Palette4{m: m, k: k}
	var q palBuilder
	q.pass(p, src)
	if !q.nonempty {
		return p, nil
	}
	chunks := (k + paletteSection - 1) / paletteSection
	if int64(q.codes)*2+int64(q.bytes)+int64(chunks) >= int64(len(src)) {
		p.words = 0
		p.raw = make([]int8, len(src))
		copy(p.raw, src)
		return p, nil
	}
	p.flags = make([]byte, chunks)
	p.code = make([]uint16, q.codes)
	p.data = make([]byte, q.bytes)
	q.pass(p, src)
	return p, nil
}
