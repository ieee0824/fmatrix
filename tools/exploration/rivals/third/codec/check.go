// go run check.go
// Self-contained specification of the 16-row 48/52-byte code.
package main

import (
	"encoding/binary"
	"fmt"
	"math/bits"
	"unsafe"
)

const (
	full      = uint32(0xffffff)
	highLimit = 15 << 15
	shortBit  = uint64(1) << 63
)

func check(b bool) {
	if !b {
		panic("invariant")
	}
}

type group struct {
	invA, invAB uint32
	start32     uint16
	na, nb, nc  byte
	oa, ob, oc  byte
}

type decoder struct {
	page   [480]uint16
	groups [44]group
	m8     [256]byte
	m7     [128]byte
}

type encoder struct {
	gid [9][9]byte
	r8  [256]byte
	r7  [128]byte
}

type combo struct{ a, b, c, size int }

func makeMasks(fwd, rev []byte, width int) (off, n [9]int) {
	pos := 0
	for k := 0; k <= width; k++ {
		off[k] = pos
		for x := 0; x < 1<<width; x++ {
			if bits.OnesCount(uint(x)) != k {
				continue
			}
			fwd[pos] = byte(x)
			rev[x] = byte(n[k])
			pos++
			n[k]++
		}
	}
	check(pos == 1<<width)
	return
}

func inv(d int) uint32 { return uint32(((1 << 30) + d - 1) / d) }

func makeTables() (d decoder, e encoder, size int) {
	off8, n8 := makeMasks(d.m8[:], e.r8[:], 8)
	off7, n7 := makeMasks(d.m7[:], e.r7[:], 7)
	var big, small, order []combo
	for a := 0; a <= 8; a++ {
		for b := 0; b <= 8-a; b++ {
			c := 8 - a - b
			if c > 7 {
				continue
			}
			p := combo{a, b, c, (n8[a]*n8[b]*n7[c] + 31) &^ 31}
			if p.size < 1024 {
				small = append(small, p)
			} else {
				big = append(big, p)
			}
		}
	}
	check(len(small) == 15 && len(big) == 29)
	for i, p := range big {
		order = append(order, p)
		if i < len(small) {
			order = append(order, small[i])
		}
	}
	for i, p := range order {
		a, b, c := p.a, p.b, p.c
		e.gid[a][b] = byte(i)
		d.groups[i] = group{inv(n8[a]), inv(n8[a] * n8[b]), uint16(size / 32),
			byte(n8[a]), byte(n8[b]), byte(n7[c]), byte(off8[a]), byte(off8[b]), byte(off7[c])}
		size += p.size
	}
	check(size <= highLimit)
	for p := range d.page {
		first := 0
		for first+1 < len(order) && int(d.groups[first+1].start32) <= 32*p {
			first++
		}
		v := first
		for j := 1; j <= 2; j++ {
			end := 31
			if first+j < len(order) {
				k := int(d.groups[first+j].start32) - 32*p - 1
				if k < end {
					end = k
				}
			}
			check(end >= 0)
			v |= end << (6 + 5*(j-1))
		}
		if first+3 < len(order) {
			check(int(d.groups[first+3].start32) >= 32*(p+1))
		}
		d.page[p] = uint16(v)
	}
	return
}

func (e *encoder) pack(d *decoder, m uint32) uint32 {
	check(m&1 == 1 && m <= full && bits.OnesCount32(m) == 16)
	h := (full ^ m) >> 1
	a, b, c := byte(h), byte(h>>8), byte(h>>16)
	g := d.groups[e.gid[bits.OnesCount8(a)][bits.OnesCount8(b)]]
	return uint32(g.start32)<<5 + uint32(e.r8[a]) +
		uint32(g.na)*(uint32(e.r8[b])+uint32(g.nb)*uint32(e.r7[c]))
}

func (d *decoder) unpack(r uint32) (uint32, bool) {
	if r >= highLimit {
		return 0, false
	}
	p := d.page[r>>10]
	slot := uint16((r >> 5) & 31)
	j := p & 63
	if slot > ((p >> 6) & 31) {
		j++
	}
	if slot > (p >> 11) {
		j++
	}
	g := d.groups[j]
	q := r - (uint32(g.start32) << 5)
	u := uint32((uint64(q) * uint64(g.invA)) >> 30)
	v := uint32((uint64(q) * uint64(g.invAB)) >> 30)
	if v >= uint32(g.nc) {
		return 0, false
	}
	a := d.m8[uint32(g.oa)+q-u*uint32(g.na)]
	b := d.m8[uint32(g.ob)+u-v*uint32(g.nb)]
	c := d.m7[uint32(g.oc)+v]
	h := uint32(a) | uint32(b)<<8 | uint32(c)<<16
	return full ^ (h << 1), true
}

type item struct {
	x byte
	r uint32
}
type stream struct {
	data []byte
	bit  int
}

// Least significant bit first. Deliberately simple, not a timed kernel.
func (s *stream) put(v uint64, n int) {
	for n > 0 {
		if s.bit&7 == 0 {
			s.data = append(s.data, 0)
		}
		k := 8 - (s.bit & 7)
		if n < k {
			k = n
		}
		s.data[s.bit>>3] |= byte(v&((1<<k)-1)) << (s.bit & 7)
		v >>= k
		s.bit += k
		n -= k
	}
	check(v == 0)
}
func (s *stream) get(n int) (v uint64) {
	i := 0
	for n > 0 {
		k := 8 - (s.bit & 7)
		if n < k {
			k = n
		}
		v |= (uint64(s.data[s.bit>>3]>>(s.bit&7)) & ((1 << k) - 1)) << i
		i += k
		s.bit += k
		n -= k
	}
	return
}
func anchor(a []item) (int, bool) {
	lo, hi, id := 0, 0, 0
	for i, u := range a {
		x := ((int(u.x) - int(a[0].x) + 64) & 127) - 64
		if x < lo {
			lo, id = x, i
		}
		if x > hi {
			hi = x
		}
	}
	return id, hi-lo <= 23
}
func (s *stream) pack16(a []item) {
	id, short := anchor(a)
	var high uint64
	for i := 15; i >= 0; i-- {
		check(a[i].x < 128 && a[i].r < highLimit)
		high = high*15 + uint64(a[i].r>>15)
	}
	check(high < shortBit)
	if short {
		high |= shortBit
	}
	s.put(high, 64)
	for _, u := range a {
		s.put(uint64(u.r&32767), 15)
	}
	if !short {
		for _, u := range a {
			s.put(uint64(u.x), 7)
		}
		return
	}
	origin := a[id].x
	s.put(uint64(origin), 7)
	s.put(uint64(id), 4)
	var digits [15]uint64
	j := 0
	for i, u := range a {
		if i == id {
			continue
		}
		digits[j] = uint64((u.x - origin) & 127)
		check(digits[j] < 24)
		j++
	}
	var v uint64
	for i := 4; i >= 0; i-- {
		v = v*24 + digits[i]
	}
	s.put(v, 23)
	v = 0
	for i := 14; i >= 5; i-- {
		v = v*24 + digits[i]
	}
	s.put(v, 46)
}
func (s *stream) unpack16(a []item) {
	h := s.get(64)
	short := h&shortBit != 0
	h &= shortBit - 1
	for i := range a {
		a[i].r = uint32((h%15)<<15 | s.get(15))
		h /= 15
	}
	check(h == 0)
	if !short {
		for i := range a {
			a[i].x = byte(s.get(7))
		}
		return
	}
	origin, id := byte(s.get(7)), int(s.get(4))
	d0, d1 := s.get(23), s.get(46)
	j := 0
	for i := range a {
		if i == id {
			a[i].x = origin
			continue
		}
		p := &d0
		if j >= 5 {
			p = &d1
		}
		a[i].x = (origin + byte(*p%24)) & 127
		*p /= 24
		j++
	}
	check(d0 == 0 && d1 == 0)
}
func pack(a []item) []byte {
	s := stream{}
	for len(a) >= 16 {
		s.pack16(a[:16])
		a = a[16:]
	}
	for _, u := range a {
		s.put(uint64(u.r)|uint64(u.x)<<19, 26)
	}
	return s.data
}
func unpack(data []byte, a []item) {
	s := stream{data: data}
	for len(a) >= 16 {
		s.unpack16(a[:16])
		a = a[16:]
	}
	for i := range a {
		v := s.get(26)
		a[i] = item{byte(v >> 19), uint32(v & 0x7ffff)}
	}
	check((s.bit+7)/8 == len(data))
	if s.bit&7 != 0 {
		check(data[len(data)-1]>>(s.bit&7) == 0)
	}
}
func roundtrip(a []item, want int) {
	p := pack(a)
	check(len(p) == want)
	b := make([]item, len(a))
	unpack(p, b)
	for i := range a {
		check(a[i] == b[i])
	}
}
func oracle(a []item) bool {
	for x := 0; x < 128; x++ {
		ok := true
		for _, v := range a {
			if (int(v.x)-x)&127 > 23 {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}
func main() {
	d, e, n := makeTables()
	check(unsafe.Sizeof(d) == 2048)
	var values []uint32
	for r := uint32(0); r < 1<<19; r++ {
		m, ok := d.unpack(r)
		if !ok {
			continue
		}
		check(e.pack(&d, m) == r)
		values = append(values, r)
	}
	check(len(values) == 490314)
	fmt.Printf("decoder=%d padded=%d valid=%d invalid=%d\n", unsafe.Sizeof(d), n, len(values), (1<<19)-len(values))
	max := values[len(values)-1]
	check(max>>15 == 14)
	var a [16]item
	for x := 0; x < 128; x++ {
		for id := 0; id < 16; id++ {
			for i := range a {
				a[i] = item{byte((x + 23) & 127), max}
			}
			a[id].x = byte(x)
			p := pack(a[:])
			check(binary.LittleEndian.Uint64(p[:8])>>63 == 1)
			roundtrip(a[:], 48)
		}
	}
	for i := 0; i < 128; i++ {
		for j := 0; j < 128; j++ {
			for k := range a {
				a[k] = item{[3]byte{0, byte(i), byte(j)}[k%3], values[(i*128+j+k)%len(values)]}
			}
			_, ok := anchor(a[:])
			check(ok == oracle(a[:]))
			if ok {
				roundtrip(a[:], 48)
			} else {
				roundtrip(a[:], 52)
			}
		}
	}
	data := make([]item, len(values))
	for i, v := range values {
		x := (i * 47) & 127
		if (i/16)&1 == 0 {
			x = (120 + i%16) & 127
		}
		data[i] = item{byte(x), v}
	}
	size := len(data) / 32 * 100
	if (len(data)/16)&1 != 0 {
		size += 48
	}
	size += (len(data)%16*26 + 7) / 8
	roundtrip(data, size)
	for t := 0; t < 16; t++ {
		roundtrip(data[:32+t], 100+(26*t+7)/8)
	}
	fmt.Println("all valid ranks, 128x16 maximal compact blocks, 128^2 triples, mixed blocks and 16 tail lengths passed")
}
