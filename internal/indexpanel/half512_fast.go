//go:build !armprobe || (positionprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"

	"fmatrix/internal/arbor"
)

// halfFast512 has the same checked shape, recipe and pair contract as
// batch512. The caller fills the zero prefix. The hint is never trusted.
func halfFast512(a []int8, m int, r *arbor.Recipe, extra []byte, hint int) ([]byte, error) {
	start := 18 + 2*r.Count() + len(extra)
	var s halfFast512Tile
	var data, dst []byte
	if hint >= 0 && hint <= m*128 {
		data = make([]byte, start+halfFast512Reserve(m, hint))
		dst = data[start:]
	}
	lo, hi, ok := s.write(dst, a, m, r, extra)
	if !ok {
		return nil, ErrShape
	}
	end := start + lo + hi
	if end > len(data) {
		// An invalid or short estimate already counted all tiles,
		// including any that didn't fit. Retry once with exact space.
		data = make([]byte, end)
		if l, h, valid := s.write(data[start:], a, m, r, extra); !valid || l != lo || h != hi {
			return nil, ErrShape
		}
	} else if end < len(data) {
		if hint > lo/2 {
			out := make([]byte, end)
			copy(out[start:start+lo], dst[:lo])
			copy(out[start+lo:], dst[len(dst)-hi:])
			return out, nil
		}
		copy(dst[lo:lo+hi], dst[len(dst)-hi:])
	}
	return data[:end], nil
}

func halfFast512Reserve(m, terms int) int {
	// Distinct lengths stay distinct on replacing t by 128-t.
	groups := batch512GroupBound(m, min(terms, 128*m-terms))
	return 2*terms + m + (m+255)/256 + 2*groups
}

type halfFast512Tile struct {
	b    batch512Block
	desc [256]uint32
	bin  [129]batch512Bucket
	tail [1 + 2*129 + 256]byte
}

// A tile stages exactly one byte per ID at the high end, in reverse
// row order but in forward ID order within each row. A descriptor holds
// the distance back from the end to the row's end, old count and extra
// count in 16/8/8 bits. There are at most 32768 IDs in a tile.
func (s *halfFast512Tile) write(dst []byte, a []int8, m int, r *arbor.Recipe, extra []byte) (lo, hi int, ok bool) {
	for base := 0; base < m; base += 256 {
		n := min(256, m-base)
		var free []byte
		if lo+hi < len(dst) {
			free = dst[lo : len(dst)-hi]
		}
		clear(s.bin[:])
		terms := 0
		for first := 0; first < n; first += 32 {
			rows := min(32, n-first)
			if !s.b.build(a[(base+first)*128:], rows, r, extra) {
				return 0, 0, false
			}
			terms = s.stage(free, terms, first, rows)
		}
		h := s.layout()
		if 2*terms+h <= len(free) {
			s.order(n)
			if terms != 0 {
				s.expand(free, n, terms)
			}
			copy(free[len(free)-h:], s.tail[len(s.tail)-h:])
		}
		lo += 2 * terms
		hi += h
	}
	return lo, hi, true
}

func (s *halfFast512Tile) stageGo(dst []byte, terms, first, rows int) int {
	for i := range rows {
		old, high := s.b.cursor[i], uint32(s.b.high[i])
		w := int(old + high)
		s.bin[w].n++
		s.desc[first+i] = uint32(terms)<<16 | old<<8 | high
		terms += w
		if w != 0 && terms <= len(dst) {
			copy(dst[len(dst)-terms:], s.b.compact(i))
		}
	}
	return terms
}

func (s *halfFast512Tile) layout() int {
	count, front, back := 0, 0, len(s.tail)-1
	for w := range s.bin {
		g := &s.bin[w]
		if g.n == 0 {
			continue
		}
		count++
		g.front = uint16(front)
		front += int(g.n)
		back -= 2
		s.tail[back+1], s.tail[back] = byte(w), byte(g.n-1)
		g.back = uint16(back)
		back -= int(g.n)
	}
	s.tail[len(s.tail)-1] = byte(count)
	return len(s.tail) - back
}

// Reuse the dead 256 masks as descriptors sorted by length. Each
// bucket's increasing descriptor cursor and decreasing position cursor
// are advanced together, preserving the original order within a length.
func (s *halfFast512Tile) orderGo(n int) {
	for i, d := range s.desc[:n] {
		g := &s.bin[byte(d>>8)+byte(d)]
		s.b.mask[g.front] = d
		g.front++
		g.back--
		s.tail[g.back] = byte(i)
	}
}

func (s *halfFast512Tile) expand(free []byte, n, terms int) {
	src := free[len(free)-terms:]
	rows := s.b.mask[s.bin[0].n:n]
	if len(free) < 3*terms {
		// Final halfwords would overwrite unread IDs. The first T
		// bytes are still disjoint from the last T. Gather there in
		// sorted order and widen backwards in place, no tile replay.
		at := 0
		for i, d := range rows {
			end := terms - int(d>>16)
			w := int(byte(d>>8) + byte(d))
			copy(free[at:at+w], src[end-w:end])
			at += w
			rows[i] = uint32(terms-at)<<16 | d&0xffff
		}
		src = free[:terms]
	}
	halfFast512Wide(free[:2*terms], src, rows)
}

func halfFast512WideGo(dst, src []byte, rows []uint32) {
	out := len(dst)
	for i := len(rows) - 1; i >= 0; i-- {
		d := rows[i]
		p := len(src) - int(d>>16)
		for range byte(d) {
			p--
			out -= 2
			binary.LittleEndian.PutUint16(dst[out:], (uint16(src[p])+256)<<3)
		}
		for range byte(d >> 8) {
			p--
			out -= 2
			binary.LittleEndian.PutUint16(dst[out:], (uint16(src[p])+1)<<3)
		}
	}
}
