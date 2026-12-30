package main

import (
	"math/bits"
	"slices"
	"unsafe"
)

// Straightforward row-major exact-integer controls. Do not require
// lossy conversion of a or b, or omit materialization of zero rows.
func dense(dst []int64, a []int8, b []int64, m, k, n int) {
	if n == 1 {
		for i := range m {
			var v int64
			for j, x := range a[i*k : (i+1)*k] {
				v += int64(x) * b[j]
			}
			dst[i] = v
		}
		return
	}
	if n == 4 {
		for i := range m {
			var p, q, r, s int64
			for j, x := range a[i*k : (i+1)*k] {
				y := b[4*j : 4*j+4]
				v := int64(x)
				p += v * y[0]
				q += v * y[1]
				r += v * y[2]
				s += v * y[3]
			}
			dst[4*i], dst[4*i+1], dst[4*i+2], dst[4*i+3] = p, q, r, s
		}
		return
	}
	for i := range m {
		d := dst[i*n : (i+1)*n]
		clear(d)
		for j, v := range a[i*k : (i+1)*k] {
			for t, x := range b[j*n : (j+1)*n] {
				d[t] += int64(v) * x
			}
		}
	}
}

// A general CSR and a second control storing deltas from each
// column's modal value. The baseline term is rebuilt for every RHS.
// The latter can subtract. The most negative residual is -255.
type sparse struct {
	offsets []uint32
	index   []uint16
	values  []int16
	common  bool
}

func csr(d sample, common bool) plan {
	check(d.k <= 65535, "CSR column overflow")
	a := &sparse{common: common}
	p := plan{}
	mode := make([]int16, d.k)
	if common {
		for j := range d.k {
			var count [256]int
			for i := range d.m {
				count[uint8(d.a[i*d.k+j])]++
			}
			x := 0
			for z, v := range count {
				if v > count[x] {
					x = z
				}
			}
			mode[j] = int16(int8(x))
		}
	}
	unit := !common && d.binary
	var terms, muls, adds int
	add := func(j int, v int16) {
		if v == 0 {
			return
		}
		if v != 1 {
			muls++
		}
		if terms > 0 {
			adds++
		}
		terms++
		a.index = append(a.index, uint16(j))
		if !unit {
			a.values = append(a.values, v)
		}
	}
	a.offsets = append(a.offsets, 0)
	haveBase := false
	if common {
		for j, v := range mode {
			add(j, v)
		}
		haveBase = terms != 0
		a.offsets = append(a.offsets, uint32(len(a.index)))
	}
	for i := range d.m {
		terms = 0
		if haveBase {
			terms = 1
		}
		for j, v := range d.a[i*d.k : (i+1)*d.k] {
			add(j, int16(v)-mode[j])
		}
		a.offsets = append(a.offsets, uint32(len(a.index)))
	}
	a.index = slices.Clone(a.index)
	a.offsets = slices.Clone(a.offsets)
	a.values = slices.Clone(a.values)
	p.adds, p.muls = adds, muls
	p.payload = uint64(4*len(a.offsets) + 2*(len(a.index)+len(a.values)))
	p.retained = uint64(unsafe.Sizeof(*a)) + uint64(4*cap(a.offsets)+2*(cap(a.index)+cap(a.values)))
	p.mul = a.mul
	if common {
		p.words = 1
	}
	return p
}

func (a *sparse) mul(dst, b []int64, n int, work []int64) error {
	base := 0
	if a.common {
		base = 1
		clear(work[:n])
		for j, col := range a.index[:a.offsets[1]] {
			v := int64(a.values[j])
			p := int(col) * n
			for h, x := range b[p : p+n] {
				work[h] += v * x
			}
		}
	}
	if n == 1 {
		var common int64
		if a.common {
			common = work[0]
		}
		for r := range dst {
			lo, hi := a.offsets[r+base], a.offsets[r+base+1]
			y := common
			if len(a.values) == 0 {
				for _, x := range a.index[lo:hi] {
					y += b[x]
				}
			} else {
				for j, x := range a.index[lo:hi] {
					y += int64(a.values[int(lo)+j]) * b[x]
				}
			}
			dst[r] = y
		}
		return nil
	}
	if n == 4 {
		var w, x, y, z int64
		if a.common {
			w, x, y, z = work[0], work[1], work[2], work[3]
		}
		for i := 0; i < len(dst)/4; i++ {
			p, q, r, s := w, x, y, z
			lo, hi := a.offsets[i+base], a.offsets[i+base+1]
			if len(a.values) == 0 {
				for _, col := range a.index[lo:hi] {
					j := 4 * int(col)
					v := b[j : j+4]
					p += v[0]
					q += v[1]
					r += v[2]
					s += v[3]
				}
			} else {
				for aidx, col := range a.index[lo:hi] {
					j := 4 * int(col)
					v := b[j : j+4]
					t := int64(a.values[int(lo)+aidx])
					p += t * v[0]
					q += t * v[1]
					r += t * v[2]
					s += t * v[3]
				}
			}
			dst[4*i], dst[4*i+1], dst[4*i+2], dst[4*i+3] = p, q, r, s
		}
		return nil
	}
	for r := range len(dst) / n {
		z := dst[r*n : (r+1)*n]
		if a.common {
			copy(z, work[:n])
		} else {
			clear(z)
		}
		lo, hi := a.offsets[r+base], a.offsets[r+base+1]
		for j, col := range a.index[lo:hi] {
			v := int64(1)
			if len(a.values) > 0 {
				v = int64(a.values[int(lo)+j])
			}
			p := int(col) * n
			for h, x := range b[p : p+n] {
				z[h] += v * x
			}
		}
	}
	return nil
}

func bitrows(d sample) plan {
	stride := (d.k + 63) / 64
	bitsA := make([]uint64, d.m*stride)
	adds := 0
	for i := range d.m {
		nz := 0
		for j, x := range d.a[i*d.k : (i+1)*d.k] {
			if x != 0 {
				bitsA[i*stride+j/64] |= 1 << (j % 64)
				nz++
			}
		}
		adds += max(0, nz-1)
	}
	run := func(dst, b []int64, n int, work []int64) error {
		for i := range len(dst) / n {
			words := bitsA[i*stride : (i+1)*stride]
			if n == 1 {
				var v int64
				for j, w := range words {
					for ; w != 0; w &= w - 1 {
						v += b[j*64+bits.TrailingZeros64(w)]
					}
				}
				dst[i] = v
			} else {
				z := dst[i*n : (i+1)*n]
				clear(z)
				for j, w := range words {
					for ; w != 0; w &= w - 1 {
						p := (j*64 + bits.TrailingZeros64(w)) * n
						for h, x := range b[p : p+n] {
							z[h] += x
						}
					}
				}
			}
		}
		return nil
	}
	size := uint64(8 * len(bitsA))
	return plan{mul: run, adds: adds, payload: size, retained: size + uint64(unsafe.Sizeof(bitsA)+unsafe.Sizeof(stride))}
}
