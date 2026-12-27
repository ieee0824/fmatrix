//go:build !armprobe || offsetprobe

package indexpanel

// OffsetMode selects the block width or the direct rank layout.
type OffsetMode int

const (
	Stride7  OffsetMode = iota // 4 bytes, 4 reads, reselect the three middle blocks
	Stride9                    // 4 bytes, 3 reads
	Stride5                    // 4 bytes, 5 reads
	Rank5                      // 5 bytes, 3 reads, direct
	Rank5Pad                   // 6 bytes, same three ranks
)

// Offsets contains no auxiliary table. All rows fit in a circular
// window of width 24. Only the positions of its selected points matter.
type Offsets struct {
	words []uint32
	codes []byte
	mode  OffsetMode
}

func (p *Offsets) Bytes() int { return 4*len(p.words) + len(p.codes) }
func (p *Offsets) WorkLen4() int {
	switch p.mode {
	case Stride7:
		return 2 * 3124
	case Stride9:
		return 2 * 10384
	case Stride5:
		return 2 * 1461
	default:
		return 2 * 9678
	}
}

func stride7Code(x int, mask uint32) uint32 {
	j, t := x/7, x%7
	m := mask << t
	mid := m
	var y uint32
	if t < 3 {
		y = 20 + (m >> 21)
	} else {
		j++
		mid = m >> 7
		switch {
		case m>>28 == 0:
			y = ((m & 127) >> 3) - 1
		case t == 6:
			y = 14 + (m >> 28)
		default:
			y = 18 + ((m >> 6) & 1)
		}
	}
	return y | ((mid>>7)&127)<<6 | (mid&127)<<13 | ((mid>>14)&127)<<20 | uint32(j)<<27
}

// Fixed groups: the first and last masks share one item. At width
// nine we need all 32 bits of v for some positions of the window.
func strideCode(x int, mask uint32, width int) uint32 {
	if width == 7 {
		return stride7Code(x, mask)
	}
	j, t := x/width, x%width
	v := mask << t
	r := foldBlock{width: width, k: 4}
	if width == 9 {
		r.k = 6
		outer := foldOuter(&r, 9-t, int(v&511), int(v>>27))
		return uint32(outer-1) | ((v>>18)&511)<<10 | ((v>>9)&511)<<19 | uint32(j)<<28
	}
	outer := foldOuter(&r, 5-t, int(v&31), int(v>>25))
	return uint32(outer-1) | ((v>>15)&31)<<6 | ((v>>5)&31)<<11 | ((v>>20)&31)<<17 | ((v>>10)&31)<<22 | uint32(j)<<27
}

// Every seventh block has width ten, the others width nine. Normal
// masks get 0..8191. Masks spanning the two outer blocks start at
// 8192. There are 129 of these at k=6, and 49 at k=5.
func rank5Base(i int) int { return (i + i/7) * 512 }
func rank5Ends(i int) int { return 8192 + 129*i - 80*(2*(i/7)+min(2, max(0, i%7-4))) }
func rank5Width(i int) int {
	if i%7 == 6 {
		return 10
	}
	return 9
}
func rank5K(i int) int {
	if i%7 == 4 || i%7 == 5 {
		return 5
	}
	return 6
}

func rank5Code(x int, mask uint32) uint64 {
	i := ((x+1)*14 - 1) >> 7
	t := x - 128*i/14
	w := rank5Width(i)
	v := uint64(mask) << t
	head := int(v) & ((1 << w) - 1)
	v >>= w
	var word uint64
	for j := range 2 {
		u := (i + 1 + j) % 14
		l := rank5Width(u)
		word |= uint64(rank5Base(u)+int(v&((1<<l)-1))) << (13 * j)
		v >>= l
	}
	id := rank5Base(i) + head
	if v != 0 {
		r := foldBlock{width: w, k: rank5K(i)}
		id = rank5Ends(i) + foldOuter(&r, w-t, head, int(v)) - (1 << w)
	}
	return word | uint64(id)<<26
}

// PackOffsets takes rows of 16 sorted positions. Right preparation
// is deliberately deferred to every multiplication.
func PackOffsets(cols []byte, m, k, d int, mode OffsetMode) (*Offsets, error) {
	if mode < Stride7 || mode > Rank5Pad || k != 128 || d != 16 || !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	p := &Offsets{mode: mode}
	if mode >= Rank5 {
		stride := 5 + int(mode-Rank5)
		p.codes = make([]byte, m*stride)
		for i := range m {
			x, mask, ok := foldMask((*[16]byte)(cols[16*i:]))
			if !ok {
				return nil, ErrShape
			}
			word := rank5Code(x, mask)
			c := p.codes[i*stride:]
			c[0], c[1], c[2], c[3], c[4] = byte(word), byte(word>>8), byte(word>>16), byte(word>>24), byte(word>>32)
		}
	} else {
		width := [3]int{7, 9, 5}[mode]
		p.words = make([]uint32, m)
		for i := range m {
			x, mask, ok := foldMask((*[16]byte)(cols[16*i:]))
			if !ok {
				return nil, ErrShape
			}
			p.words[i] = strideCode(x, mask, width)
		}
	}
	return p, nil
}

// Decode the fields separately in Go. The ARM64 kernel instead
// duplicates the word once and combines all offsets by one MADD.
func (p *Offsets) ranks(i int) ([5]int, int) {
	if p.mode >= Rank5 {
		c := p.codes[i*(5+int(p.mode-Rank5)):]
		v := uint64(c[0]) | uint64(c[1])<<8 | uint64(c[2])<<16 | uint64(c[3])<<24 | uint64(c[4])<<32
		return [5]int{int(v & 8191), int(v >> 13 & 8191), int(v >> 26)}, 3
	}
	x := p.words[i]
	switch p.mode {
	case Stride7:
		b := int(x>>27) * 148
		return [5]int{b + 424 + int(x&63), b + int(x>>13&127), b + 148 + int(x>>6&127), b + 296 + int(x>>20&127)}, 4
	case Stride9:
		b := int(x>>28) * 641
		return [5]int{b + 1 + int(x&1023), b + 641 + int(x>>19&511), b + 1282 + int(x>>10&511)}, 3
	default:
		b := int(x>>27) * 49
		return [5]int{b + 1 + int(x&63), b + 49 + int(x>>11&31), b + 98 + int(x>>22&31), b + 147 + int(x>>6&31), b + 196 + int(x>>17&31)}, 5
	}
}
