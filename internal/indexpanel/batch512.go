//go:build !armprobe || (armprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"

	"fmatrix/internal/arbor"
)

// batch512 packs the top-position P3 stream. The caller validates the
// dimensions, recipe and extra pairs and owns the reserved zero prefix.
// The hint counts final terms after all pairs, never bytes or old IDs.
func batch512(a []int8, m int, r *arbor.Recipe, extra []byte, hint int) ([]byte, error) {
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
		lo, hi, actual, ok := s.write(buf[start:], a, m, r, extra)
		if !ok {
			return nil, ErrShape
		}
		if lo < 0 {
			if count {
				return nil, ErrShape
			}
			count = true
			continue
		}
		end := start + lo + hi
		if !count && hint > actual && end < len(buf) {
			// Do not retain an overestimate supplied by a caller.
			out := make([]byte, end)
			copy(out[start:start+lo], buf[start:start+lo])
			copy(out[start+lo:], buf[len(buf)-hi:])
			return out, nil
		}
		if end != len(buf) {
			copy(buf[start+lo:end], buf[len(buf)-hi:])
		}
		return buf[:end], nil
	}
}

// G distinct lengths require at least 0+1+...+(G-1) terms per
// tile. Across tiles, buy the cheapest next lengths first.
func batch512GroupBound(m, t int) int {
	tiles := (m + 255) / 256
	last := m - 256*(tiles-1)
	groups := 0
	for j := 0; j <= 128; j++ {
		n := tiles
		if j >= last {
			n--
		}
		if n == 0 {
			break
		}
		if j*n > t {
			return groups + t/j
		}
		t -= j * n
		groups += n
	}
	return groups
}

// The four bounds below are on three times the byte count. The slack
// on the first row of each occupied length pays part of its group header.
// See docs/BATCH512.md for the finite check and the integer limits.
func batch512Reserve(m, t int) int {
	tiles := (m + 255) / 256
	g := 6 * batch512GroupBound(m, t)
	limit := min(519*m+min(12*tiles, g), 11*m+4*t+min(339*tiles, g), 7*m+5*t+min(19*tiles, g))
	// Under the caller's m <= (maxInt-1024)/1024 guarantee the
	// factor 9 may overflow for t near 128*m. This line is then
	// weaker than the slope-5 line, even with the header allowance.
	if t < 3*m {
		limit = min(limit, 3*m+9*t+min(12*tiles, g))
	}
	return tiles + limit/3
}

type batch512Block struct {
	sproutBlock
	high [32]byte
}

// Extra pairs never refer to other extras. Consume both old masks
// immediately and scatter the new low byte backwards into the same
// row that will receive the surviving old labels from the front.
func (b *batch512Block) extrasGo(extra []byte) {
	clear(b.high[:])
	for j := 0; j < len(extra); j += 2 {
		x, y := extra[j], extra[j+1]
		v := b.mask[x] & b.mask[y]
		b.mask[x] ^= v
		b.mask[y] ^= v
		for ; v != 0; v &= v - 1 {
			i := bits.TrailingZeros32(v)
			b.high[i]++
			b.row[i][128-int(b.high[i])] = byte(j / 2)
		}
	}
}

func (b *batch512Block) build(a []int8, n int, r *arbor.Recipe, extra []byte) bool {
	if !b.sproutBuild(a, n, SproutSized, r) {
		return false
	}
	if len(extra) != 0 {
		b.extras(extra)
	} else {
		clear(b.high[:])
	}
	b.reedScatter(128 + r.Count())
	return true
}

// old+2*new <= 128: the final high suffix and the temporary reversed
// suffix are disjoint. In particular no temporary uint16 row is needed.
func (b *batch512Block) compact(i int) []byte {
	row := &b.row[i]
	old, high := int(b.cursor[i]), int(b.high[i])
	for j := 0; j < high; j++ {
		row[old+j] = row[127-j]
	}
	return row[:old+high]
}

type batch512Bucket struct {
	n, front, back uint16
}

// One tile keeps a single 32-row scatter block and only metadata for
// the remaining rows. Local byte offsets fit even at 256*43*4=44032.
type batch512Tile struct {
	b          batch512Block
	width, old [256]byte
	place      [256]uint16
	bin        [129]batch512Bucket
	tail       [1 + 2*129 + 256]byte
}

func (s *batch512Tile) write(dst []byte, a []int8, m int, r *arbor.Recipe, extra []byte) (lo, hi, terms int, ok bool) {
	for start := 0; start < m; start += 256 {
		n := min(256, m-start)
		var free []byte
		if dst != nil {
			free = dst[lo : len(dst)-hi]
		}
		h, t, u, valid := s.tile(free, a[start*128:], n, r, extra)
		if !valid || h < 0 {
			return h, 0, 0, valid
		}
		lo += h
		hi += t
		terms += u
	}
	return lo, hi, terms, true
}

// Counting sort the row positions, never the ID vectors. Initially front
// points to the next word in a bucket and back to the next reversed pos.
// Walking input positions in ascending order is the stability condition.
func (s *batch512Tile) layout(n int, count bool) (int, int) {
	groups, lo, hi := 0, 0, len(s.tail)-1
	for w := range s.bin {
		g := &s.bin[w]
		size := int(g.n)
		if size == 0 {
			continue
		}
		groups++
		g.front = uint16(lo)
		lo += 4 * ((w + 2) / 3) * size
		tag := 171
		if w != 0 {
			tag = 171 - w - (w-1)/3
		}
		hi -= 2
		s.tail[hi+1] = byte(tag)
		s.tail[hi] = byte(size - 1)
		if w == 0 || w >= 3 {
			g.back = uint16(hi)
			hi -= size
		}
	}
	s.tail[len(s.tail)-1] = byte(groups)
	if !count {
		for i := range n {
			w := s.width[i]
			g := &s.bin[w]
			s.place[i] = g.front
			g.front += 4 * uint16((w+2)/3)
			if w == 0 || w >= 3 {
				g.back--
				s.tail[g.back] = byte(i)
			}
		}
	}
	return lo, len(s.tail) - hi
}

// Stage a byte per ID at the uncommitted high end. Keep the final
// 32-row block in b itself. Do not touch the staged IDs once any part
// of that row intersects the complete low output interval. Affected
// blocks can be regenerated from a, with the same stable destinations.
func (s *batch512Tile) tile(dst []byte, a []int8, n int, r *arbor.Recipe, extra []byte) (int, int, int, bool) {
	clear(s.bin[:])
	count := dst == nil
	last := (n - 1) &^ 31
	terms, temp := 0, len(dst)
	for j := 0; j < n; j += 32 {
		rows := min(32, n-j)
		if !s.b.build(a[128*j:], rows, r, extra) {
			return 0, 0, 0, false
		}
		for i := range rows {
			base := byte(s.b.cursor[i])
			w := base + s.b.high[i]
			s.bin[w].n++
			terms += int(w)
			if !count {
				s.width[j+i], s.old[j+i] = w, base
				if j < last && w != 0 {
					temp -= int(w)
					if temp < 0 {
						return -1, 0, 0, true
					}
					copy(dst[temp:temp+int(w)], s.b.compact(i))
				}
			}
		}
	}
	low, high := s.layout(n, count)
	if count {
		return low, high, terms, true
	}
	if low+high > len(dst) {
		return -1, 0, 0, true
	}
	temp = len(dst)
	next := 0
	for ; next < last; next++ {
		w := int(s.width[next])
		if temp-w < low {
			break
		}
		if w != 0 {
			batch512Put(dst[s.place[next]:low], dst[temp-w:temp], int(s.old[next]), next)
			temp -= w
		}
	}
	// Positions already include all preceding rows, so the cached last
	// block can be emitted before replaying any intervening blocks.
	s.emit(dst[:low], last, last, n)
	for j := next &^ 31; j < last; j += 32 {
		if !s.b.build(a[128*j:], 32, r, extra) {
			return 0, 0, 0, false
		}
		s.emit(dst[:low], j, max(next, j), j+32)
	}
	copy(dst[len(dst)-high:], s.tail[len(s.tail)-high:])
	return low, high, terms, true
}

func (s *batch512Tile) emit(dst []byte, base, start, end int) {
	for i := start; i < end; i++ {
		if s.width[i] != 0 {
			batch512Put(dst[s.place[i]:], s.b.compact(i-base), int(s.old[i]), i)
		}
	}
}

// One byte is enough within either bank. Add 1 to old IDs or 256
// to extended IDs. A selector never carries into the next 9-bit slot.
func batch512Put(dst, ids []byte, old, pos int) {
	n := len(ids)
	if n <= 2 {
		v := uint32(pos) << 24
		if n == 1 {
			x := uint32(ids[0]) + 1
			if old == 0 {
				x += 255
			}
			v |= x << 9
		} else {
			v |= uint32(ids[0]) | uint32(ids[1])<<9
			v += 1 + 1<<9
			if old < 2 {
				v += 255 << 9
			}
			if old == 0 {
				v += 255
			}
		}
		binary.LittleEndian.PutUint32(dst, v)
		return
	}
	// Work backwards. Padding, if any, is on the first word only.
	end := 4 * ((n + 2) / 3)
	for n >= 3 {
		n -= 3
		end -= 4
		v := uint32(ids[n]) | uint32(ids[n+1])<<9 | uint32(ids[n+2])<<18
		v += 1 + 1<<9 + 1<<18
		if old < n+3 {
			v += 255 << 18
			if old < n+2 {
				v += 255 << 9
			}
			if old <= n {
				v += 255
			}
		}
		binary.LittleEndian.PutUint32(dst[end:], v)
	}
	if n != 0 {
		v := uint32(ids[n-1]) + 1
		if old < n {
			v += 255
		}
		v <<= 18
		if n == 2 {
			v += (uint32(ids[0]) + 1) << 9
			if old == 0 {
				v += 255 << 9
			}
		}
		binary.LittleEndian.PutUint32(dst, v)
	}
}
