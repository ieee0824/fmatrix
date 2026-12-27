// go run check.go check25.go
// This file runs the alternative 25-position codec before check.go.
// Packet lengths and the long form match check.go. The short layout
// differs, so choose one codec for the entire stream.
package main

import (
	"encoding/binary"
	"fmt"
	"math/big"
)

const (
	A25   uint64 = 152587890625 // 25^8
	B25   uint64 = 110075314176 // 24^8
	D25          = A25 - B25
	low61        = (uint64(1) << 61) - 1
	low33        = (uint64(1) << 33) - 1
)

func pow25small(b uint64, n int) uint64 {
	x := uint64(1)
	for i := 0; i < n; i++ {
		x *= b
	}
	return x
}
func rankDigits25(a []byte, positive bool) uint64 {
	b, c := uint64(25), byte(0)
	if positive {
		b, c = 24, 1
	}
	x := uint64(0)
	for i := len(a) - 1; i >= 0; i-- {
		check(a[i] >= c && a[i] < 25)
		x = x*b + uint64(a[i]-c)
	}
	return x
}
func putDigits25(a []byte, x uint64, positive bool) {
	b, c := uint64(25), byte(0)
	if positive {
		b, c = 24, 1
	}
	for i := range a {
		a[i] = byte(x%b) + c
		x /= b
	}
	check(x == 0)
}
func hasZero25(a []byte) bool {
	for _, v := range a {
		if v == 0 {
			return true
		}
	}
	return false
}
func rankZero25(a []byte) uint64 {
	var p uint64
	for i, d := range a {
		before := pow25small(24, i)
		if d == 0 {
			return p + rankDigits25(a[:i], true) + before*rankDigits25(a[i+1:], false)
		}
		p += before * pow25small(25, 7-i)
	}
	panic("zero missing")
}
func putZero25(a []byte, p uint64) {
	for i := range a {
		before := pow25small(24, i)
		n := before * pow25small(25, 7-i)
		if p < n {
			putDigits25(a[:i], p%before, true)
			a[i] = 0
			putDigits25(a[i+1:], p/before, false)
			return
		}
		p -= n
	}
	panic("invalid zero rank")
}
func pair25(d []byte) (uint64, uint64) {
	if hasZero25(d[:8]) {
		return rankZero25(d[:8]), rankDigits25(d[8:], false)
	}
	return rankZero25(d[8:]), A25 + rankDigits25(d[:8], true)
}
func unpair25(d []byte, p, q uint64) {
	check(p < D25 && q < A25+B25)
	if q < A25 {
		putZero25(d[:8], p)
		putDigits25(d[8:], q, false)
	} else {
		putDigits25(d[:8], q-A25, true)
		putZero25(d[8:], p)
	}
}
func pack25(a []item) []byte {
	s := stream{}
	id, _ := anchor(a)
	origin := a[id].x
	var d [16]byte
	for i, u := range a {
		d[i] = (u.x - origin) & 127
		if d[i] >= 25 {
			s.pack16(a)
			return s.data
		}
	}
	p, q := pair25(d[:])
	v := p >> 33
	for i := 15; i >= 1; i-- {
		v = v*15 + uint64(a[i].r>>15)
	}
	check(v <= low61)
	s.put(shortBit|v|(uint64((a[0].r>>15)&3)<<61), 64)
	for _, u := range a {
		s.put(uint64(u.r&32767), 15)
	}
	s.put(uint64(a[0].r>>17), 2)
	s.put(uint64(origin), 7)
	s.put(p&low33, 33)
	s.put(q, 38)
	check(s.bit == 384)
	return s.data
}
func unpack25(data []byte, a []item) {
	s := stream{data: data}
	if binary.LittleEndian.Uint64(data)&shortBit == 0 {
		s.unpack16(a)
		return
	}
	hdr := s.get(64)
	v := hdr & low61
	a[0].r = uint32(s.get(15) | ((hdr>>61)&3)<<15)
	for i := 1; i < 16; i++ {
		a[i].r = uint32(s.get(15) | (v%15)<<15)
		v /= 15
	}
	check(v < 5)
	a[0].r |= uint32(s.get(2)) << 17
	origin := byte(s.get(7))
	p, q := (v<<33)|s.get(33), s.get(38)
	var d [16]byte
	unpair25(d[:], p, q)
	for i := range a {
		a[i].x = (origin + d[i]) & 127
	}
}
func test25(a [16]item, want int) {
	data := pack25(a[:])
	check(len(data) == want)
	var b [16]item
	unpack25(data, b[:])
	check(a == b)
}

// Use arbitrary precision only for checking the count inequalities.
func bound25(w int64) bool {
	pow := func(x int64) *big.Int { return new(big.Int).Exp(big.NewInt(x), big.NewInt(16), nil) }
	N := pow(128 * 490314)
	S := new(big.Int).Sub(pow(w), pow(w-1))
	S.Mul(S, pow(490314))
	S.Lsh(S, 7)
	z := new(big.Int).Sub(N, S)
	z.Add(z, new(big.Int).Lsh(S, 32))
	return z.Cmp(new(big.Int).Lsh(big.NewInt(1), 416)) <= 0
}
func init() {
	check(bound25(25) && !bound25(26))
	check(5*pow25small(15, 15) < 1<<61 && D25 <= 5<<33 && A25+B25 <= 1<<38)
	d, _, _ := makeTables()
	var r [15]uint32
	for j := range r {
		for v := uint32(j << 15); ; v++ {
			check(v>>15 == uint32(j))
			if _, ok := d.unpack(v); ok {
				r[j] = v
				break
			}
		}
	}
	var a [16]item
	var digits [16]byte
	bounds := []uint64{0, D25 - 1}
	off := uint64(0)
	for j := 0; j < 8; j++ {
		n := pow25small(24, j) * pow25small(25, 7-j)
		bounds = append(bounds, off, off+n-1)
		off += n
	}
	check(off == D25)
	for j := uint64(1); j <= 4; j++ {
		bounds = append(bounds, (j<<33)-1, j<<33)
	}
	for _, p := range bounds {
		for _, q := range []uint64{0, A25 - 1, A25, A25 + B25 - 1} {
			unpair25(digits[:], p, q)
			pp, qq := pair25(digits[:])
			check(p == pp && q == qq)
			for x := 0; x < 128; x++ {
				for i, v := range digits {
					a[i] = item{(byte(x) + v) & 127, r[(x+i)%15]}
				}
				test25(a, 48)
			}
		}
	}
	for i := 0; i < 128; i++ {
		for j := 0; j < 128; j++ {
			for k := range a {
				a[k] = item{[3]byte{0, byte(i), byte(j)}[k%3], r[14]}
			}
			fits := false
			for _, v := range []int{0, i, j} {
				if ((0-v)&127) < 25 && ((i-v)&127) < 25 && ((j-v)&127) < 25 {
					fits = true
				}
			}
			if fits {
				test25(a, 48)
			} else {
				test25(a, 52)
			}
		}
	}
	fmt.Println("25-position codec: mixed-radix boundaries, rotations, triples, Kraft w25=yes w26=no passed")
}
