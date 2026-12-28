//go:build !armprobe || (reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"encoding/binary"
	"math/bits"

	"fmatrix/internal/arbor"
)

type ReclaimMode byte

const (
	ReclaimFour ReclaimMode = iota
	ReclaimThree
	ReclaimTop3
	ReclaimTop4
	ReclaimPack
)

// Reclaim holds only the left stream and its instructions. The first
// 127 sums, if present, use the same representation as Pairs512.
// Additional sums occupy existing table positions, never new ones.
type Reclaim Pairs512

func (p *Reclaim) Bytes() int        { return len(p.data) }
func (p *Reclaim) BackingBytes() int { return cap(p.data) }
func (p *Reclaim) WorkLen4() int {
	return 2 * (129 + min(127, int(binary.LittleEndian.Uint16(p.data))))
}

// Each sum combines two disjoint sets of base columns. Tables have
// four signed 16-bit lanes. Even the sum of 128 terms of magnitude 128
// fits in one lane. Replacement values are never inputs to another pair.
func validReclaim(r *arbor.Recipe, program []byte) bool {
	if !r.Valid(128, arbor.Center) || len(program)%3 != 0 || len(program) > 254*3 || len(program) > 0 && r.Count() != 127 {
		return false
	}
	var support [256][2]uint64
	for j := range 128 {
		support[1+j][j/64] = 1 << (j % 64)
	}
	for j := range r.Count() {
		x, y := r.Pair(j)
		a, b := support[1+x], support[1+y]
		if a[0]&b[0] != 0 || a[1]&b[1] != 0 {
			return false
		}
		support[129+j] = [2]uint64{a[0] | b[0], a[1] | b[1]}
	}
	var gone [256]bool
	for i := 0; i < len(program); i += 3 {
		x, y, z := program[i], program[i+1], program[i+2]
		if x == 0 || x >= y || z == 0 || gone[x] || gone[y] || gone[z] {
			return false
		}
		a, b := support[x], support[y]
		if a[0]&b[0] != 0 || a[1]&b[1] != 0 {
			return false
		}
		gone[z] = true
	}
	return true
}

// Record the surviving physical IDs in ascending order. Check z in
// every block, including blocks in which neither input occurs. Header
// validation alone cannot establish safety on a different left.
func collectReclaim(a []int8, m int, r *arbor.Recipe, program []byte, hint int) (pairsRows, error) {
	if hint < 0 || hint > 128*m {
		hint = 0
	}
	s := pairsRows{make([]int, m+1), make([]uint16, hint)}
	var b sproutBlock
	last := 128 + r.Count()
	for base := 0; base < m; base += 32 {
		n := min(32, m-base)
		if !b.sproutBuild(a[base*128:], n, SproutSized, r) || !b.reclaimMasks(program) {
			return pairsRows{}, ErrShape
		}
		var cursor [32]int
		for _, mask := range b.mask[:last] {
			for mask != 0 {
				cursor[bits.TrailingZeros32(mask)]++
				mask &= mask - 1
			}
		}
		for j := range n {
			at := s.at[base+j]
			s.at[base+j+1] = at + cursor[j]
			cursor[j] = at
		}
		if s.at[base+n] > len(s.ids) {
			buf := make([]uint16, 128*m)
			copy(buf, s.ids[:s.at[base]])
			s.ids = buf
		}
		for j, mask := range b.mask[:last] {
			for mask != 0 {
				i := bits.TrailingZeros32(mask)
				s.ids[cursor[i]] = uint16(j + 1)
				cursor[i]++
				mask &= mask - 1
			}
		}
	}
	s.ids = s.ids[:s.at[m]]
	return s, nil
}

// PackReclaim validates a left-specific, one-based sequence of x,y,z
// triples. The centered recipe itself has zero-based pairs. An incorrect
// reservation can cause a retry but must never select a different row.
func PackReclaim(a []int8, m, k int, mode ReclaimMode, r *arbor.Recipe, program []byte, hint int) (*Reclaim, error) {
	if m <= 0 || k != 128 || m > len(a)/128 || len(a) != 128*m || m > (int(^uint(0)>>1)-1024)/1024 || mode > ReclaimPack || !validReclaim(r, program) {
		return nil, ErrShape
	}
	layout := [...]Pairs512Mode{PairsFour, PairsOld3, PairsOldTop, pairsFourTop, PairsFour}[mode]
	end := 18 + 2*r.Count()
	start := (end + len(program) + 3) &^ 3
	var data []byte
	if mode == ReclaimPack {
		var err error
		data, err = fourFast512(a, m, r, program, hint)
		if err != nil {
			return nil, err
		}
	} else {
		rows, err := collectReclaim(a, m, r, program, hint)
		if err != nil {
			return nil, err
		}
		data = rows.pack(start, layout)
	}
	binary.LittleEndian.PutUint16(data, uint16(r.Count()+len(program)/3))
	copy(data[2:18], r[2:18])
	copy(data[18:end], r[arbor.Header:])
	copy(data[end:start], program)
	return &Reclaim{data, m, start, layout}, nil
}

func (p *Reclaim) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.m <= 0 || len(dst) != 4*p.m || len(b) != 512 || len(w) < p.WorkLen4() {
		return ErrShape
	}
	if p.reclaimNative(dst, b, w) {
		return nil
	}
	var origin uint64
	for i := range 128 {
		v := codeInput(b, i, false)
		if p.data[2+i/8]>>(i%8)&1 != 0 {
			origin = roundAdd(origin, v, false)
			v = altMinus(v)
		}
		putRoundEntry(w, i+1, v)
	}
	putRoundEntry(w, 0, origin)
	d := int(binary.LittleEndian.Uint16(p.data))
	for j := range min(d, 127) {
		x, y := p.data[18+2*j], p.data[19+2*j]
		putRoundEntry(w, 129+j, roundAdd(roundEntry(w, 1+int(x)), roundEntry(w, 1+int(y)), false))
	}
	for i := 0; i < d-127; i++ {
		j := 272 + 3*i
		x, y, z := p.data[j], p.data[j+1], p.data[j+2]
		a, b := roundEntry(w, int(x)), roundEntry(w, int(y))
		putRoundEntry(w, int(z), roundAdd(a, b, false))
	}
	(*Pairs512)(p).read512(dst, w)
	return nil
}
