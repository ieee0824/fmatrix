//go:build !armprobe || (tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
)

// Each byte belongs to three groups of widths 3,3,2 (in any order)
// or four groups of width 2. Exactly four bytes take the last shape.
// Store a byte per nonempty XOR residual. A row needs at most 52.
type TileMode byte

const (
	TileFixed TileMode = iota
	TileSample
	TileChoose
	TileExact
	TileScalar
	TilePaired
	TileAhead
	TileOffsets
)

const tileHeader = 20
const tileWords = 2 * (1 + 12*17 + 4*12)

type Tiles struct {
	data []byte
	m    int
	mode TileMode
	pad  int
}

// For 3 columns A B C the extra entries are AC BC ABC AB. This lets
// ARM emit all four combinations with one store-multiple instruction.
var tileWidths = [4][4]byte{{3, 3, 2, 0}, {3, 2, 3, 0}, {2, 3, 3, 0}, {2, 2, 2, 2}}
var tileExtras = [8]byte{0, 0, 0, 3, 0, 0, 1, 2}

func tileSymbol(shape, residual int) uint32 {
	var word uint32
	n, start, extra := 0, 1, 9
	for _, w := range tileWidths[shape] {
		if w == 0 {
			break
		}
		part := residual & (1<<w - 1)
		if part != 0 {
			id := start + bits.TrailingZeros32(uint32(part))
			if part&(part-1) != 0 {
				id = extra
				if w == 3 {
					id += int(tileExtras[part])
				}
			}
			word |= uint32(id) << (8 * n)
			n++
		}
		residual >>= w
		start += int(w)
		extra += 1<<w - 1 - int(w)
	}
	return word | uint32(n)<<28
}

func tileMode(h []int) (int, int) {
	best, at := h[0], 0
	for i, x := range h {
		if x > best {
			best, at = x, i
		}
	}
	return best, at
}

type tileBin [52]int
type tilePick struct{ cost, base, kind int }

func (t *tileBin) pick(kind, s int) tilePick {
	// The same 9 marginal distributions suffice for all four shapes.
	bins := [4][4]byte{{0, 16, 48, 0}, {0, 40, 24, 0}, {32, 8, 24, 0}, {32, 36, 44, 48}}
	p := tilePick{kind: kind}
	shift := 0
	for j, w := range tileWidths[kind] {
		if w == 0 {
			break
		}
		b := int(bins[kind][j])
		count, x := tileMode(t[b : b+(1<<w)])
		p.base |= x << shift
		p.cost += s - count
		shift += int(w)
	}
	return p
}

func tilePlan(rows []byte, m int, mode TileMode) (base [16]byte, shapes uint32) {
	if mode == TileFixed {
		return base, 0xff000000
	}
	s := min(128, m)
	if mode == TileExact {
		s = m
	}
	var hist [16]tileBin
	for i := range s {
		at := i
		// m <= len(a)/128. Split the product to keep the midpoint
		// formula exact even for a slice near the native int limit.
		if s != m {
			d := 2*i + 1
			at = (m/256)*d + (m%256)*d/256
		}
		for j, u := range rows[at*16 : at*16+16] {
			t := &hist[j]
			x := int(u)
			if mode != TileSample || j < 12 {
				t[x&7]++
				t[16+(x>>3&7)]++
			}
			if mode != TileSample || j >= 12 {
				t[32+(x&3)]++
				t[36+(x>>2&3)]++
				t[44+(x>>4&3)]++
			}
			if mode != TileSample {
				t[8+(x>>2&7)]++
				t[24+(x>>5)]++
				t[40+(x>>3&3)]++
			}
			t[48+(x>>6)]++
		}
	}
	var best, alt [16]tilePick
	for j := range hist {
		h := &hist[j]
		if mode == TileSample {
			kind := 0
			if j >= 12 {
				kind = 3
			}
			best[j] = h.pick(kind, s)
			continue
		}
		b := h.pick(0, s)
		for kind := 1; kind <= 2; kind++ {
			if w := h.pick(kind, s); w.cost < b.cost {
				b = w
			}
		}
		best[j], alt[j] = b, h.pick(3, s)
	}
	if mode != TileSample {
		// Choose exactly four disjoint switches. The last slot wins
		// a tie so uniform data reduces to the fixed layout.
		for range 4 {
			win, delta := -1, int(^uint(0)>>1)
			for j, c := range best {
				if d := alt[j].cost - c.cost; c.kind != 3 && d <= delta {
					win, delta = j, d
				}
			}
			best[win] = alt[win]
		}
	}
	for j, c := range best {
		base[j] = byte(c.base)
		shapes |= uint32(c.kind) << (2 * j)
	}
	return
}

// The descriptor is used only during preparation. The first word in
// each pair selects a table and an XOR mask. The second word adds the
// same table base to all four byte lanes without carries.
func tileDesc(base [16]byte, shapes uint32) (desc [32]uint32) {
	index := uint32(0)
	for j, b := range base {
		kind := shapes & 3
		desc[2*j] = uint32(b) | (kind << 8)
		desc[2*j+1] = index * 0x01010101
		index += 17
		if kind == 3 {
			index -= 5
		}
		shapes >>= 2
	}
	return
}

// A nil output counts bytes without writing anything.
func tileEncodeGo(rows []byte, d *[32]uint32, out []byte, scalar bool) int {
	at := 0
	for len(rows) > 0 {
		first := at
		at++
		for j, u := range rows[:16] {
			v := int(d[2*j] ^ uint32(u))
			var word uint32
			if scalar {
				word = tileSymbol(v>>8, v&255)
			} else {
				word = tileCodes[v]
			}
			n := int(word >> 28)
			if out != nil {
				code := (word & 0x0fffffff) + d[2*j+1]
				for i := range n {
					out[at+i] = byte(code >> (8 * i))
				}
			}
			at += n
		}
		if out != nil {
			out[first] = byte(at - first - 1)
		}
		rows = rows[16:]
	}
	return at
}

func tileReorder(p *Tiles) {
	src := p.data[tileHeader:]
	size := len(src)
	if p.mode == TileOffsets {
		size += len(src) - p.m
	}
	p.pad = size & 1
	data := make([]byte, tileHeader+size+p.pad)
	copy(data, p.data[:tileHeader])
	stream := data[tileHeader:]
	head, end := p.pad, len(stream)
	for len(src) > 0 {
		n := int(src[0])
		stream[head] = byte(n)
		head++
		x := src[1 : n+1]
		if p.mode == TileOffsets {
			for _, id := range x {
				end -= 2
				binary.LittleEndian.PutUint16(stream[end:], 8*uint16(id))
			}
		} else {
			if n&1 != 0 {
				stream[head] = x[n-1]
				head++
				x = x[:n-1]
			}
			end -= len(x)
			copy(stream[end:], x)
		}
		src = src[1+n:]
	}
	p.data = data
}

// PackTiles uses no external recipe and does not retain the raw input.
func PackTiles(a []int8, m, k int, mode TileMode) (*Tiles, error) {
	if k != 128 || m < 1 || m > len(a)/128 || m*128 != len(a) || mode > TileOffsets {
		return nil, ErrShape
	}
	rows, err := packOctets(a, m, k, false, true)
	if err != nil {
		return nil, err
	}
	base, shape := tilePlan(rows, m, mode)
	desc := tileDesc(base, shape)
	n := tileEncode(rows, &desc, nil, mode == TileScalar)
	if n < m || n > 53*m {
		return nil, ErrShape
	}
	data := make([]byte, tileHeader+n)
	copy(data, base[:])
	binary.LittleEndian.PutUint32(data[16:], shape)
	if tileEncode(rows, &desc, data[tileHeader:], mode == TileScalar) != n {
		return nil, ErrShape
	}
	p := &Tiles{data: data, m: m, mode: mode}
	if mode >= TilePaired {
		tileReorder(p)
	}
	return p, nil
}

func (p *Tiles) Bytes() int    { return len(p.data) }
func (p *Tiles) WorkLen4() int { return tileWords }

func (p *Tiles) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m < 1 || len(dst) != 4*p.m || len(b) != 512 || len(w) < tileWords {
		return ErrShape
	}
	if p.tilesNative(dst, b, w) {
		return nil
	}
	p.tilesGo(dst, b, w)
	return nil
}

func tileTableGo(header []byte, b []int8, w []uint32) uint64 {
	var origin uint64
	shape := binary.LittleEndian.Uint32(header[16:])
	at := 1
	for j, mask := range header[:16] {
		for i := range 8 {
			value := codeInput(b, 8*j+i, false)
			if mask>>i&1 != 0 {
				origin = roundAdd(origin, value, false)
				value = altMinus(value)
			}
			putRoundEntry(w, at+i, value)
		}
		single := at
		at += 8
		for _, width := range tileWidths[shape&3] {
			if width == 0 {
				break
			}
			x, y := roundEntry(w, single), roundEntry(w, single+1)
			xy := roundAdd(x, y, false)
			if width == 3 {
				z := roundEntry(w, single+2)
				putRoundEntry(w, at, roundAdd(x, z, false))
				putRoundEntry(w, at+1, roundAdd(y, z, false))
				putRoundEntry(w, at+2, roundAdd(xy, z, false))
				at += 3
			}
			putRoundEntry(w, at, xy)
			at++
			single += int(width)
		}
		shape >>= 2
	}
	putRoundEntry(w, 0, origin)
	return origin
}

func (p *Tiles) tilesGo(dst []int32, b []int8, w []uint32) {
	origin := tileTableGo(p.data[:tileHeader], b, w)
	src := p.data[tileHeader:]
	head, end := p.pad, len(src)
	for i := range p.m {
		n := int(src[head])
		head++
		acc := origin
		switch p.mode {
		case TilePaired, TileAhead:
			if n&1 != 0 {
				acc = roundAdd(acc, roundEntry(w, int(src[head])), false)
				head++
				n--
			}
			for n > 0 {
				end -= 2
				acc = roundAdd(acc, roundEntry(w, int(src[end])), false)
				acc = roundAdd(acc, roundEntry(w, int(src[end+1])), false)
				n -= 2
			}
		case TileOffsets:
			for range n {
				end -= 2
				acc = roundAdd(acc, roundEntry(w, int(binary.LittleEndian.Uint16(src[end:]))/8), false)
			}
		default:
			for _, id := range src[head : head+n] {
				acc = roundAdd(acc, roundEntry(w, int(id)), false)
			}
			head += n
		}
		projectStore(dst[4*i:], acc)
	}
}
