// Package bilevel supplies exact two-level controls for cyclic products.
// Probe inputs have certified int64 output bounds. No ordering beyond
// ordinary matrix layout is assumed here.
package bilevel

import (
	"errors"
	"math/bits"
	"unsafe"
)

var ErrLevel = errors.New("bilevel: expected at most two levels per signal")

type signal struct {
	base, other  int32
	ones, offset int
	total        int64
}

// Family stores either disjoint intervals [start,stop) or bit masks
// for exactly the same positions, with independent levels per signal.
type Family struct {
	signals []signal
	data    []uint32
	runs    bool
	k       int
}

// Pack reads m rows or n columns, each of length k.
func Pack(src []int32, k int, left, runs bool) (*Family, error) {
	if k <= 0 || len(src) == 0 || len(src)%k != 0 {
		return nil, ErrLevel
	}
	count := len(src) / k
	step, stride := 1, count
	if left {
		step, stride = k, 1
	}
	words := (k-1)/32 + 1
	out := &Family{signals: make([]signal, count), k: k, runs: runs}
	if !runs {
		out.data = make([]uint32, words*count)
	}
	size := 0
	for i := range count {
		row := src[i*step:]
		x := signal{base: row[0], other: row[0], offset: size}
		if runs {
			in := false
			for j := 1; j < k; j++ {
				v := row[j*stride]
				if (v != x.base) != in {
					size++
					in = !in
				}
				if in {
					if x.ones != 0 && v != x.other {
						return nil, ErrLevel
					}
					x.other = v
					x.ones++
				}
			}
			if in {
				size++
			}
		} else {
			buf := out.data[size : size+words]
			for j := 1; j < k; j++ {
				v := row[j*stride]
				if v != x.base {
					if x.ones != 0 && v != x.other {
						return nil, ErrLevel
					}
					x.other = v
					x.ones++
					buf[j>>5] |= 1 << uint(j&31)
				}
			}
			size += words
		}
		x.total = int64(x.base)*int64(k-x.ones) + int64(x.other)*int64(x.ones)
		out.signals[i] = x
	}
	if runs {
		out.data = make([]uint32, size)
		at := 0
		for i, x := range out.signals {
			row := src[i*step:]
			in := false
			for j := 1; j < k; j++ {
				if (row[j*stride] != x.base) != in {
					out.data[at] = uint32(j)
					at++
					in = !in
				}
			}
			if in {
				out.data[at] = uint32(k)
				at++
			}
		}
	}
	return out, nil
}

func (p *Family) Bytes() int64 {
	return int64(unsafe.Sizeof(signal{}))*int64(cap(p.signals)) + 4*int64(cap(p.data))
}

func (p *Family) row(i int) []uint32 {
	stop := len(p.data)
	if i+1 < len(p.signals) {
		stop = p.signals[i+1].offset
	}
	return p.data[p.signals[i].offset:stop]
}

func intersect(a, b []uint32) int {
	sum := 0
	for len(a) >= 2 && len(b) >= 2 {
		hi, lo := min(a[1], b[1]), max(a[0], b[0])
		if hi > lo {
			sum += int(hi - lo)
		}
		if a[1] == hi {
			a = a[2:]
		}
		if b[1] == hi {
			b = b[2:]
		}
	}
	return sum
}

func cardinality(a, b []uint32) int {
	total := 0
	for i, v := range a {
		total += bits.OnesCount32(v & b[i])
	}
	return total
}

// Mul handles compatible families using the same format.
func Mul(dst []int64, a, b *Family) {
	n := len(b.signals)
	for i := range a.signals {
		x := &a.signals[i]
		row := a.row(i)
		dx := int64(x.other) - int64(x.base)
		for j := range b.signals {
			y := &b.signals[j]
			col := b.row(j)
			var c int
			if a.runs {
				c = intersect(row, col)
			} else {
				c = cardinality(row, col)
			}
			dst[i*n+j] = int64(x.base)*y.total + dx*(int64(x.ones)*int64(y.base)+int64(c)*(int64(y.other)-int64(y.base)))
		}
	}
}
