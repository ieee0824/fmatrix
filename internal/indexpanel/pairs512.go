//go:build !armprobe || (pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"

	"fmatrix/internal/arbor"
)

// Pairs512Mode fixes the stream and traversal. The suffix on 512 refers
// to the maximum number of table entries, including the initial value.
type Pairs512Mode byte

const (
	PairsFour Pairs512Mode = iota
	PairsOld3
	PairsEmpty3
	PairsOldTop
	PairsSerial
	PairsHalf
	PairsTriple
	PairsTop
	PairsJoin
	PairsSave
	PairsBatch
	// Only PackReclaim accepts the mixed short format. PackPairs512
	// keeps its existing public range through PairsBatch.
	pairsFourTop
)

// Table position zero holds the origin. The other positions are
// positive IDs plus one. Only the last 256 pairs may have IDs >= 255
// and these are never used as children.
type Pairs512 struct {
	data     []byte
	m, start int
	mode     Pairs512Mode
}

func (p *Pairs512) Bytes() int        { return len(p.data) }
func (p *Pairs512) BackingBytes() int { return cap(p.data) }
func (p *Pairs512) WorkLen4() int     { return 2 * (129 + int(binary.LittleEndian.Uint16(p.data))) }

type pairsRows struct {
	at  []int
	ids []uint16
}

func (s *pairsRows) row(i int) []uint16 { return s.ids[s.at[i]:s.at[i+1]] }

// Reference conversion. Resolve an entire set of 32 row masks, then
// scatter increasing IDs into their original rows. A bad hint affects
// only the amount of temporary storage.
func collect512(a []int8, m int, r *arbor.Recipe, extra []byte, hint int) (pairsRows, error) {
	if hint < 0 || hint > 128*m {
		hint = 0
	}
	s := pairsRows{make([]int, m+1), make([]uint16, hint)}
	var b sproutBlock
	var more [256]uint32
	last := 128 + r.Count()
	for base := 0; base < m; base += 32 {
		n := min(32, m-base)
		if !b.sproutBuild(a[base*128:], n, SproutSized, r) {
			return pairsRows{}, ErrShape
		}
		for j := 0; j < len(extra); j += 2 {
			x, y := extra[j], extra[j+1]
			z := b.mask[x] & b.mask[y]
			b.mask[x] ^= z
			b.mask[y] ^= z
			more[j/2] = z
		}
		var pos [32]int
		for _, mask := range [...][]uint32{b.mask[:last], more[:len(extra)/2]} {
			for _, v := range mask {
				for ; v != 0; v &= v - 1 {
					pos[bits.TrailingZeros32(v)]++
				}
			}
		}
		for i := range n {
			off := s.at[base+i]
			s.at[base+i+1] = off + pos[i]
			pos[i] = off
		}
		if s.at[base+n] > len(s.ids) {
			buf := make([]uint16, m*128)
			copy(buf, s.ids[:s.at[base]])
			s.ids = buf
		}
		id := uint16(1)
		for _, mask := range [...][]uint32{b.mask[:last], more[:len(extra)/2]} {
			for _, v := range mask {
				for ; v != 0; v &= v - 1 {
					i := bits.TrailingZeros32(v)
					s.ids[pos[i]] = id
					pos[i]++
				}
				id++
			}
		}
	}
	s.ids = s.ids[:s.at[m]]
	return s, nil
}

// PackPairs512 accepts a structurally checked centered recipe. The first
// three small-table modes ignore any extension pairs. Empty3 builds the
// larger table but intentionally does not use its additional IDs.
// before and after are allocation hints only. The frame is not retained.
func PackPairs512(a []int8, m, k int, mode Pairs512Mode, r *arbor.Recipe, extra []byte, before, after int) (*Pairs512, error) {
	if m <= 0 || k != 128 || m > len(a)/128 || len(a) != m*128 || m > (int(^uint(0)>>1)-1024)/1024 ||
		mode > PairsBatch || !r.Valid(128, arbor.Center) || len(extra) > 512 || len(extra)&1 != 0 ||
		len(extra) != 0 && r.Count() != 127 {
		return nil, ErrShape
	}
	for j := 0; j < len(extra); j += 2 {
		if extra[j] >= extra[j+1] || extra[j+1] == 255 {
			return nil, ErrShape
		}
	}
	if mode == PairsFour || mode == PairsOld3 || mode == PairsOldTop {
		extra = nil
	}
	d := r.Count() + len(extra)/2
	start := 18 + 2*d
	if mode != PairsSerial && mode != PairsHalf {
		start = (start + 3) &^ 3
	}
	var data []byte
	if mode == PairsBatch {
		var err error
		data, err = batch512(a, m, r, extra, after)
		if err != nil {
			return nil, err
		}
	} else {
		active, hint := extra, after
		if mode <= PairsOldTop {
			active, hint = nil, before
		}
		s, err := collect512(a, m, r, active, hint)
		if err != nil {
			return nil, err
		}
		data = s.pack(start, mode)
	}
	binary.LittleEndian.PutUint16(data, uint16(d))
	copy(data[2:18], r[2:18])
	end := 18 + 2*r.Count()
	copy(data[18:end], r[arbor.Header:])
	copy(data[end:start], extra)
	return &Pairs512{data, m, start, mode}, nil
}

// Mul4 rebuilds the table from b for every call. Each row is written
// directly to its original destination, with no permutation of dst.
func (p *Pairs512) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if !p.pairsNative(dst, b, w) {
		p.pairsGo(dst, b, w)
	}
	return nil
}

func (p *Pairs512) pairsGo(dst []int32, b []int8, w []uint32) {
	var origin uint64
	for i := range 128 {
		v := codeInput(b, i, false)
		if p.data[2+i/8]>>(i&7)&1 != 0 {
			origin = roundAdd(origin, v, false)
			v = altMinus(v)
		}
		putRoundEntry(w, i+1, v)
	}
	putRoundEntry(w, 0, origin)
	d := int(binary.LittleEndian.Uint16(p.data))
	for j := range d {
		x := roundEntry(w, 1+int(p.data[18+2*j]))
		y := roundEntry(w, 1+int(p.data[19+2*j]))
		putRoundEntry(w, 129+j, roundAdd(x, y, false))
	}
	p.read512(dst, w)
}

type reader512 struct {
	data   []byte
	lo, hi int
	w      []uint32
}

func (v *reader512) back() int { v.hi--; return int(v.data[v.hi]) }
func (v *reader512) word() uint32 {
	v.lo += 4
	return binary.LittleEndian.Uint32(v.data[v.lo-4:])
}
func (v *reader512) wide(t int) uint64 {
	a := roundEntry(v.w, 0)
	for range t {
		j := binary.LittleEndian.Uint16(v.data[v.lo:]) >> 3
		v.lo += 2
		a = roundAdd(a, roundEntry(v.w, int(j)), false)
	}
	return a
}

func (v *reader512) normal(mode Pairs512Mode, t int) (int, uint64) {
	if mode == pairsFourTop && t != 1 && t != 2 {
		mode = PairsFour
	}
	if mode == PairsHalf {
		return v.back(), v.wide(t)
	}
	a := roundEntry(v.w, 0)
	if mode == PairsFour && t < 3 {
		for range t {
			a = roundAdd(a, roundEntry(v.w, v.back()), false)
		}
		return v.back(), a
	}
	per, width, mask := 3, 9, uint32(511)
	if mode == PairsFour {
		per, width, mask = 4, 8, 255
	}
	pos := -1
	var x uint32
	for left := t; left > 0; {
		x = v.word()
		n := (left-1)%per + 1
		if left == t && t < per {
			if mode == PairsOldTop || mode >= PairsTop {
				pos = int(x >> 24)
				x <<= 9
			} else {
				pos = int(x & 255)
			}
		}
		for slot := per - n; slot < per; slot++ {
			j := (x >> (slot * width)) & mask
			a = roundAdd(a, roundEntry(v.w, int(j)), false)
		}
		left -= n
	}
	if pos < 0 {
		pos = v.back()
	}
	return pos, a
}

func (v *reader512) fourRows(dst []int32, t, h int) {
	var x uint32
	slot := 0
	for i := range 4 {
		acc := roundEntry(v.w, 0)
		for k := range t {
			var j int
			if h >= 0 {
				u := int(v.data[v.lo])
				v.lo++
				j = 256 - u
				if k >= t-h {
					j = 256 + u
				}
			} else {
				if slot == 0 {
					x = v.word()
				}
				j = int(x >> (slot * 9) & 511)
				slot = (slot + 1) % 3
			}
			acc = roundAdd(acc, roundEntry(v.w, j), false)
		}
		pos := int(x >> 24)
		if i < 3 || slot == 0 {
			pos = v.back()
		}
		projectStore(dst[4*pos:], acc)
	}
}

// Decode only internally constructed buffers. A malformed tag never
// serves as an unchecked destination on the native path either.
func width512(mode Pairs512Mode, tag int) (int, int) {
	switch mode {
	case PairsFour, pairsFourTop:
		return 128 - tag, -1
	case PairsHalf:
		return tag, -1
	}
	if tag <= 171 {
		if tag == 171 {
			return 0, -1
		}
		if tag < 1 || tag&3 == 3 {
			panic("pairs512 invalid width")
		}
		return 3*(42-tag/4) + 3 - (tag & 3), -1
	}
	if mode == PairsJoin && tag < 180 {
		return tag - 171, -1
	}
	if mode == PairsSave {
		if tag >= 190 && tag < 194 {
			return tag - 185, -1
		}
		h := tag - 172
		for t := 1; t <= 4; t++ {
			if h <= t {
				return t, h
			}
			h -= t + 1
		}
	}
	panic("pairs512 invalid group")
}

func (p *Pairs512) read512(dst []int32, w []uint32) {
	v := reader512{p.data, p.start, len(p.data), w}
	if p.mode == PairsSerial {
		for i := range p.m {
			projectStore(dst[4*i:], v.wide(v.back()))
		}
	} else {
		for base := 0; base < p.m; base += 256 {
			tile := dst[4*base:]
			for g := v.back(); g > 0; g-- {
				tag := v.back()
				t, h := width512(p.mode, tag)
				for n := v.back() + 1; n > 0; n-- {
					if tag >= 172 {
						v.fourRows(tile, t, h)
						continue
					}
					pos, acc := v.normal(p.mode, t)
					projectStore(tile[4*pos:], acc)
				}
			}
		}
	}
	if v.lo != v.hi {
		panic("pairs512 framing")
	}
}
