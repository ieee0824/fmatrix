//go:build !armprobe || (reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"
	"unsafe"

	"fmatrix/internal/arbor"
)

// The caller checks shape, recipe and program structure. A nonempty
// program requires 127 old pairs. Check every matrix byte and every
// overwritten destination here, even if the supplied hint is short.
func fourFast512(a []int8, m int, r *arbor.Recipe, program []byte, hint int) ([]byte, error) {
	start := (18 + 2*r.Count() + len(program) + 3) &^ 3
	var s fourFast512Tile
	var data, dst []byte
	if hint >= 0 && hint <= m*128 {
		data = make([]byte, start+fourFast512Reserve(m, hint))
		dst = data[start:]
	}
	lo, hi, terms, ok := s.write(dst, a, m, r, program)
	if !ok {
		return nil, ErrShape
	}
	end := start + lo + hi
	if end > len(data) {
		data = make([]byte, end)
		if l, h, t, valid := s.write(data[start:], a, m, r, program); !valid || l != lo || h != hi || t != terms {
			return nil, ErrShape
		}
	} else if end < len(data) {
		if hint > terms {
			out := make([]byte, end)
			copy(out[start:start+lo], dst[:lo])
			copy(out[start+lo:], dst[len(dst)-hi:])
			return out, nil
		}
		copy(dst[lo:lo+hi], dst[len(dst)-hi:])
	}
	return data[:end], nil
}

// Bound the row bytes and charge just the uncovered part of a two-byte
// header to the first row of each width. See docs/FOUR512_FAST.md.
func fourFast512Reserve(m, t int) int {
	tiles := (m + 255) / 256
	g := 2 * batch512GroupBound(m, min(t, 128*m-t))
	base := 4*m + t
	limit := min(129*m+min(8*tiles, g), base+min(93*tiles, g))
	// Intermediate slopes around the corners at 5 and 125 terms.
	forward := t - 5*m
	limit = min(limit, base+(forward+16*tiles)/4, base+(forward+180*tiles)/16,
		base+(forward+680*tiles)/32, base+(125*m-t+20*tiles)/4)
	if t <= 5*m {
		limit = min(limit, (5*m+8*t+min(34*tiles, 5*g))/5)
	}
	return tiles + limit
}

type fourFast512Tile struct {
	b     sproutBlock
	width [256]byte
	slot  [256]uint16
	bin   [129]batch512Bucket
}

// Per row the reverse stream takes 1,2,3,0,1,... bytes. Above three
// bytes per row, only widths 1 and 2 can leave any unpaid header bytes.
// These 772 bytes fit in the dead mask array, including the tile count.
func (s *fourFast512Tile) tail() *[772]byte {
	return (*[772]byte)(unsafe.Pointer(&s.b.mask))
}

func (s *fourFast512Tile) write(dst []byte, a []int8, m int, r *arbor.Recipe, program []byte) (lo, hi, terms int, ok bool) {
	for base := 0; base < m; base += 256 {
		n := min(256, m-base)
		var free []byte
		if lo+hi < len(dst) {
			free = dst[lo : len(dst)-hi]
		}
		clear(s.bin[:])
		top, low := len(free)&^3, 0
		for first := 0; first < n; first += 32 {
			rows := min(32, n-first)
			if !s.b.sproutBuild(a[(base+first)*128:], rows, SproutSized, r) || !s.b.reclaimMasks(program) {
				return 0, 0, 0, false
			}
			s.b.fourScatter(128 + r.Count())
			var t int
			low, t = s.stage(free[:top], low, first, rows)
			terms += t
		}
		high := s.layout()
		if low+high <= len(free) {
			s.finish(free[:top], n, low)
			tail := s.tail()
			copy(free[len(free)-high:], tail[len(tail)-high:])
		}
		lo += low
		hi += high
	}
	return lo, hi, terms, true
}

// Descending masks and descending row cursors put the ascending,
// one-based IDs at the right edge of each row, ready for word moves.
func (b *sproutBlock) fourScatterGo(last int) {
	clear(b.cursor[:])
	for j := last - 1; j >= 0; j-- {
		for v := b.mask[j]; v != 0; v &= v - 1 {
			i := bits.TrailingZeros32(v)
			b.cursor[i]++
			b.row[i][128-b.cursor[i]] = byte(j + 1)
		}
	}
}

// Short rows stay in slot until placement. Larger rows go backwards
// into the free suffix in final byte order, with leading zero padding
// or the row number in the one empty byte of a three-ID word.
func (s *fourFast512Tile) stageGo(dst []byte, used, first, rows int) (size, terms int) {
	size = used
	for i := range rows {
		w := int(s.b.cursor[i])
		p := first + i
		row := &s.b.row[i]
		s.width[p] = byte(w)
		s.bin[w].n++
		terms += w
		switch w {
		case 0:
		case 1:
			s.slot[p] = uint16(row[127])
		case 2:
			s.slot[p] = binary.LittleEndian.Uint16(row[126:])
		default:
			b := (w + 3) &^ 3
			size += b
			if size <= len(dst) {
				out := dst[len(dst)-size : len(dst)-size+b]
				copy(out, row[128-b:])
				clear(out[:b-w])
				if w == 3 {
					out[0] = byte(p)
				}
			}
		}
	}
	return size, terms
}

func (s *fourFast512Tile) layout() int {
	tail := s.tail()
	count, front, back := 0, 0, len(tail)-1
	for w := range s.bin {
		g := &s.bin[w]
		if g.n == 0 {
			continue
		}
		count++
		back -= 2
		tail[back+1], tail[back] = byte(128-w), byte(g.n-1)
		g.front, g.back = uint16(front), uint16(back)
		if w < 3 {
			back -= (1 + w) * int(g.n)
		} else {
			front += ((w + 3) &^ 3) * int(g.n)
			if w > 3 {
				back -= int(g.n)
			}
		}
	}
	tail[len(tail)-1] = byte(count)
	return len(tail) - back
}

// A nil destination records the target offset of each long row in its
// unused slot. This is only needed for a large overlapping tile.
func (s *fourFast512Tile) placeGo(dst, src []byte, first, end int) {
	tail := s.tail()
	at := len(src)
	for i := first; i < end; i++ {
		w := int(s.width[i])
		g := &s.bin[w]
		if w < 3 {
			if w != 0 {
				g.back--
				tail[g.back] = byte(s.slot[i])
				if w == 2 {
					g.back--
					tail[g.back] = byte(s.slot[i] >> 8)
				}
			}
		} else {
			b := (w + 3) &^ 3
			if dst == nil {
				s.slot[i] = g.front
			} else {
				at -= b
				copy(dst[int(g.front):int(g.front)+b], src[at:at+b])
			}
			g.front += uint16(b)
		}
		if w != 3 {
			g.back--
			tail[g.back] = byte(i)
		}
	}
}

func (s *fourFast512Tile) words(i int) int {
	w := int(s.width[i])
	if w < 3 {
		return 0
	}
	return (w + 3) / 4
}

func (s *fourFast512Tile) finish(free []byte, n, low int) {
	at := len(free) - low
	if at >= low {
		s.place(free[:low], free[at:], 0, n)
		return
	}
	// Protect only complete rows intersecting the final word range.
	split, cut := n, at
	for cut < low {
		split--
		cut += 4 * s.words(split)
	}
	if cut-at > 4096 {
		s.rotate(free, n, at/4, low/4)
		return
	}
	tmp := (*[4096]byte)(unsafe.Pointer(&s.b.row))[:cut-at]
	copy(tmp, free[at:cut])
	if split > 0 {
		s.place(free[:low], free[cut:], 0, split)
	}
	s.place(free[:low], tmp, split, n)
}

// A tile contains at most 8192 words. Sample the owner every four
// words, skipping empty or short rows through the next links. The
// resulting 3840-byte index fits in the dead 4096-byte scatter rows.
type fourFast512Map struct {
	seen [256]uint32
	base [256]uint16
	row  [2048]byte
	next [256]byte
}

// As in batch512Tile.fastRotate, move one displaced word at a time.
// Staged words [gap,gap+count) map bijectively to [0,count).
func (s *fourFast512Tile) rotate(dst []byte, n, gap, count int) {
	s.placeGo(nil, nil, 0, n)
	m := (*fourFast512Map)(unsafe.Pointer(&s.b.row))
	clear(m.seen[:(count+31)/32])
	previous := byte(0)
	for i := range n {
		if s.width[i] >= 3 {
			m.next[i], previous = previous, byte(i)
		}
	}
	at := 0
	for i := n - 1; i >= 0; i-- {
		m.base[i] = uint16(at)
		next := at + s.words(i)
		for k := (at + 3) &^ 3; k < next; k += 4 {
			m.row[k/4] = byte(i)
		}
		at = next
	}
	words := unsafe.Slice((*uint32)(unsafe.Pointer(&dst[0])), gap+count)
	for i := range n {
		first := int(m.base[i])
		for j := first; j < first+s.words(i); j++ {
			if m.seen[j>>5]&(1<<uint(j&31)) != 0 {
				continue
			}
			v, u, row := words[gap+j], j, i
			for {
				m.seen[u>>5] |= 1 << uint(u&31)
				out := int(s.slot[row])/4 + u - int(m.base[row])
				u = out - gap
				if u < 0 || m.seen[u>>5]&(1<<uint(u&31)) != 0 {
					words[out] = v
					break
				}
				v, words[out] = words[out], v
				row = int(m.row[u>>2])
				for u >= int(m.base[row])+s.words(row) {
					row = int(m.next[row])
				}
			}
		}
	}
}
