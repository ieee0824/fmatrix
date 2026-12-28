//go:build !armprobe || (armprobe && positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"unsafe"

	"fmatrix/internal/arbor"
)

// batchFast512 has the same checked-input contract, bounds and output
// as batch512. Keep complete words, not raw selectors, in the unused
// end of the result. Each 32-row block can now be packed in one call.
func batchFast512(a []int8, m int, r *arbor.Recipe, extra []byte, hint int) ([]byte, error) {
	start := (18 + 2*r.Count() + len(extra) + 3) &^ 3
	var s batch512Tile
	count := hint < 0 || hint > 128*m
	for {
		var reserve int
		if count {
			lo, hi, _, ok := s.write(nil, a, m, r, extra)
			if !ok {
				return nil, ErrShape
			}
			reserve = lo + hi
		} else {
			reserve = batch512Reserve(m, hint)
		}
		buf := make([]byte, start+reserve)
		lo, hi, terms := start, 0, 0
		for j := 0; j < m; j += 256 {
			l, h, t, ok := s.fastTile(buf[lo:len(buf)-hi], a[j*128:], min(256, m-j), r, extra)
			if !ok {
				return nil, ErrShape
			}
			if l < 0 {
				if count {
					return nil, ErrShape
				}
				lo = -1
				break
			}
			lo += l
			hi += h
			terms += t
		}
		if lo < 0 {
			count = true
			continue
		}
		end := lo + hi
		if !count && hint > terms && end < len(buf) {
			dst := make([]byte, end)
			copy(dst[start:lo], buf[start:lo])
			copy(dst[lo:], buf[len(buf)-hi:])
			return dst, nil
		}
		if end < len(buf) {
			copy(buf[lo:end], buf[len(buf)-hi:])
		}
		return buf[:end], nil
	}
}

// This variant reuses old[] for the byte count of a packed row, at
// most 172. No per-row destination array is needed in the common case.
func (s *batch512Tile) fastMeasureGo(first, rows int) (size, terms int) {
	for j := range rows {
		w := byte(s.b.cursor[j]) + s.b.high[j]
		b := 4 * ((w + 2) / 3)
		s.width[first+j], s.old[first+j] = w, b
		s.bin[w].n++
		size += int(b)
		terms += int(w)
	}
	return size, terms
}

// Reverse row order in the temporary stream. Word order inside each
// row stays unchanged, so the final step needs only aligned copies.
func (s *batch512Tile) fastWordsGo(dst []byte, first, rows int) {
	end := len(dst)
	for j := range rows {
		if b := int(s.old[first+j]); b != 0 {
			end -= b
			batch512Put(dst[end:end+b], s.b.compact(j), int(s.b.cursor[j]), first+j)
		}
	}
}

// layout(n,true) left the cursors at their initial values. Advance
// both while visiting original row numbers in strictly increasing order.
func (s *batch512Tile) fastPlaceGo(dst, src []byte, first, end int) {
	at := len(src)
	for i := first; i < end; i++ {
		w, b := s.width[i], int(s.old[i])
		g := &s.bin[w]
		if w == 0 || w >= 3 {
			g.back--
			s.tail[g.back] = byte(i)
		}
		if b != 0 {
			at -= b
			copy(dst[int(g.front):int(g.front)+b], src[at:at+b])
			g.front += uint16(b)
		}
	}
}

const batch512FastScratch = int(unsafe.Sizeof(batch512Block{}))

// 11,008 words are possible in one tile. A 16-bit permutation vector
// would need 22 KiB. Each row is a translation of a consecutive interval,
// so keep only the row covering every fourth source word, the row starts
// one visited bit per word and a link past empty rows. These 4,896
// bytes fit in the dead block.
type batch512FastMap struct {
	seen [256 * 43 / 32]uint32
	base [256]uint16
	row  [256 * 43 / 4]byte
	next [256]byte
}

// The staged rows occupy words [gap,gap+count), the final output
// occupies [0,count). Each source has one destination and vice versa.
// Carry a single displaced word along a path or cycle. A write to a
// previously visited source can finish the path, since its original
// value was already carried away. No input masks have to be rebuilt.
func (s *batch512Tile) fastRotate(dst []byte, n, gap, count int) {
	m := (*batch512FastMap)(unsafe.Pointer(&s.b))
	clear(m.seen[:(count+31)/32])
	// Layout was computed in count-only mode. Obtain the exact
	// stable destinations for this rare overlapping case as well.
	s.layout(n, false)
	previous := byte(0)
	for i := 0; i < n; i++ {
		if s.old[i] != 0 {
			m.next[i], previous = previous, byte(i)
		}
	}
	at := 0
	for i := n - 1; i >= 0; i-- {
		m.base[i] = uint16(at)
		next := at + int(s.old[i])/4
		for k := (at + 3) &^ 3; k < next; k += 4 {
			m.row[k/4] = byte(i)
		}
		at = next
	}
	words := unsafe.Slice((*uint32)(unsafe.Pointer(&dst[0])), gap+count)
	for i := 0; i < n; i++ {
		first := int(m.base[i])
		for j := first; j < first+int(s.old[i])/4; j++ {
			if m.seen[j>>5]&(1<<uint(j&31)) != 0 {
				continue
			}
			v, u, row := words[gap+j], j, i
			for {
				m.seen[u>>5] |= 1 << uint(u&31)
				out := int(s.place[row])/4 + u - int(m.base[row])
				u = out - gap
				if u < 0 || m.seen[u>>5]&(1<<uint(u&31)) != 0 {
					words[out] = v
					break
				}
				v, words[out] = words[out], v
				row = int(m.row[u>>2])
				// At most three nonempty row boundaries can occur
				// after the first word of this four-word interval.
				for u >= int(m.base[row])+int(s.old[row])/4 {
					row = int(m.next[row])
				}
			}
		}
	}
}

// Every row occupies a multiple of four bytes. Split only between
// complete rows. Above the split the original stream is safe even if
// a preceding row overwrites the entire output range [0,low).
func (s *batch512Tile) fastTile(dst []byte, a []int8, n int, r *arbor.Recipe, extra []byte) (int, int, int, bool) {
	clear(s.bin[:])
	top := len(dst) &^ 3
	at, terms := top, 0
	for j := 0; j < n; j += 32 {
		rows := min(32, n-j)
		if !s.b.build(a[j*128:], rows, r, extra) {
			return 0, 0, 0, false
		}
		b, t := s.fastMeasure(j, rows)
		if b > at {
			return -1, 0, 0, true
		}
		if b != 0 {
			s.fastWords(dst[at-b:at], j, rows)
			at -= b
		}
		terms += t
	}
	low, high := s.layout(n, true)
	if low+high > len(dst) {
		return -1, 0, 0, true
	}
	if at >= low {
		s.fastPlace(dst[:low], dst[at:top], 0, n)
	} else {
		split, cut := n, at
		for cut < low {
			split--
			cut += int(s.old[split])
		}
		if cut-at > batch512FastScratch {
			s.fastRotate(dst, n, at/4, low/4)
		} else {
			// b is pointer-free. Its masks, row counts and bytes are
			// all dead now and are reconstructed by the next build.
			tmp := unsafe.Slice((*byte)(unsafe.Pointer(&s.b)), batch512FastScratch)[:cut-at]
			copy(tmp, dst[at:cut])
			if split > 0 {
				s.fastPlace(dst[:low], dst[cut:top], 0, split)
			}
			s.fastPlace(dst[:low], tmp, split, n)
		}
	}
	copy(dst[len(dst)-high:], s.tail[len(s.tail)-high:])
	return low, high, terms, true
}
