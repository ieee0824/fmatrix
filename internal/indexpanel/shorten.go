//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe && octetprobe && pairvoteprobe && splitvoteprobe && jumpprobe && affineprobe && shortenprobe)

package indexpanel

import "math/bits"

// A partition has at most 256 parents numbered in order of first
// occurrence. In the next byte the first letter of a parent goes
// straight into head. Later letters are stored by exact key. ID zero
// is always a first child, so an overflow slot needs only one byte.
// The five arrays occupy exactly 4096 bytes, including a representative
// row offset for each surviving code. Counters and boundaries are extra.
type shortTables struct {
	head   [256]uint16 // letter in the high byte, child ID in the low byte
	key    [256]uint16 // parent:letter, in order of first encounter
	slot   [512]byte
	row    [256]uint16
	rename [8][256]byte
}

type shortBuilder struct {
	shortTables
	seen, n, steps int
	end, size      [8]int
}

// Each unseen parent will introduce at least one new key. For a
// non-first child there is room iff n-seen < 256-parents.
func (s *shortBuilder) extra(key uint16, spare int, row uint16) int {
	h := (uint32(key) * 0x9e3779b9) >> 23
	for {
		id := s.slot[h]
		if id == 0 {
			if s.n-s.seen == spare {
				return -1
			}
			s.slot[h] = byte(s.n)
			s.key[s.n], s.row[s.n] = key, row
			s.n++
			return s.n - 1
		}
		if s.key[id] == key {
			return int(id)
		}
		// At most 255 secondary keys can occupy the 512 slots.
		h = (h + 1) & 511
	}
}

func (s *shortBuilder) first(p, b byte, row uint16) byte {
	id := byte(s.n)
	s.head[p] = uint16(b)<<8 | uint16(id)
	s.key[id], s.row[id] = uint16(p)<<8|uint16(b), row
	s.seen++
	s.n++
	return id
}

// Rebuild at a shorter prefix. Only old IDs are traversed, never rows.
// First encounters of the merged keys retain the correct relative
// order. The destination index never passes the source index.
func (s *shortBuilder) shrink(mask byte, end int) {
	old := s.n
	step := s.steps
	s.end[step], s.size[step] = end, old
	s.steps++
	s.n, s.seen = 0, 0
	clear(s.slot[:])
	for i := range old {
		x := s.key[i]
		p, b := byte(x>>8), byte(x)&mask
		var id byte
		if int(p) == s.seen {
			id = s.first(p, b, s.row[i])
		} else if v := s.head[p]; byte(v>>8) == b {
			id = byte(v)
		} else {
			// No new keys can be introduced by removing columns.
			id = byte(s.extra(uint16(p)<<8|uint16(b), 256, s.row[i]))
		}
		s.rename[step][i] = id
	}
}

// Translate each affected row once, composing through all subsequent
// contractions. A single row can trigger several contractions; an empty
// interval still participates in the composition.
func (s *shortBuilder) relabel(code []byte) {
	for e := s.steps - 1; e >= 0; e-- {
		at := &s.rename[e]
		if e+1 < s.steps {
			next := &s.rename[e+1]
			for j := range s.size[e] {
				at[j] = next[at[j]]
			}
		}
		lo := 0
		if e > 0 {
			lo = s.end[e-1]
		}
		span := code[lo:s.end[e]]
		for i, id := range span {
			span[i] = at[id]
		}
	}
}

// A window reads up to eight cyclic columns. The final window of an
// unmodified table must mask previously consumed bits after wrapping.
type shortWindow struct {
	a, b, shift, split uint
	keep               byte
	length             int
}

func shortRead(k, j, width int, active peelMask) shortWindow {
	w := shortWindow{uint(j >> 5), uint(((j + 7) % k) >> 5), uint(j & 31), uint(min(32-(j&31), k-j)), byte((1 << width) - 1), width}
	w.keep &= w.letter(&active)
	return w
}

func (w shortWindow) letter(x *peelMask) byte {
	return byte(x[w.a&3]>>w.shift|x[w.b&3]<<w.split) & w.keep
}

// No rollback is required. A rejected prefix cannot fit even if every
// later row from a known parent repeats a key we have already seen.
func (s *shortBuilder) scan(rows []peelMask, code []byte, parents int, w shortWindow) (int, int) {
	s.steps, s.n, s.seen = 0, 0, 0
	clear(s.slot[:])
	spare := 256 - parents
	for i := range rows {
		p := code[i]
		b := w.letter(&rows[i])
		if int(p) == s.seen {
			code[i] = s.first(p, b, uint16(i))
			continue
		}
		for {
			if v := s.head[p]; byte(v>>8) == b {
				code[i] = byte(v)
				break
			}
			id := s.extra(uint16(p)<<8|uint16(b), spare, uint16(i))
			if id >= 0 {
				code[i] = byte(id)
				break
			}
			// Inactive columns cannot introduce the first split.
			w.length = bits.Len8(w.keep) - 1
			w.keep &= byte((1 << w.length) - 1)
			s.shrink(w.keep, i)
			b &= w.keep
		}
	}
	s.relabel(code)
	return s.n, w.length
}
