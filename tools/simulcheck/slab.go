package main

import (
	"fmatrix/internal/benchpair"
	"math/bits"
)

type slabBlock struct {
	guard          slabGuard
	start, size, u int
	a              geoMask
}
type slabPlan struct {
	m, k, h, width, count, rows int
	masks                       *overlapMasks
	blocks                      []slabBlock
	packed                      *[benchpair.Changes][]float32
	raw                         []float32
	alert                       []int32
}
type slabStats struct {
	scans, visits, alarms, unsafe, dots, items, changed int
}

func (r *rowData) slabPacked() (b [benchpair.Changes][]float32) {
	if r.n < 4 || r.n%4 != 0 || r.k < 1 || r.k > 2047 || r.m < 1 {
		panic("slab shape")
	}
	h := r.n / 4
	for j, src := range r.b {
		b[j] = make([]float32, r.k*h)
		for l := range r.k {
			for i := range h {
				x := src[l*r.n+i:]
				b[j][l*h+i] = float32(int(x[0]) + 64*(int(x[h])+64*(int(x[2*h])+64*int(x[3*h]))))
			}
		}
	}
	return
}

func (r *rowData) slabs(width, rows int, m *overlapMasks, b *[benchpair.Changes][]float32) *slabPlan {
	if width < 32 || width > 64 || rows < 1 || r.k > 2047 {
		panic("slab partition")
	}
	rows = min(rows, r.m)
	count, h := (r.k+width-1)/width, r.n/4
	p := &slabPlan{m: r.m, k: r.k, h: h, width: width, count: count, rows: rows, masks: m, blocks: make([]slabBlock, r.m*count), packed: b, raw: make([]float32, h*rows*count), alert: make([]int32, h)}
	for row := range r.m {
		for t := range count {
			start := t * width
			size := min(width, r.k-start)
			var a [1]geoMask
			geoMaskLine(a[:], r.a[row*r.k+start:], size, 1)
			u := bits.OnesCount64(a[0].nonzero)
			p.blocks[row*count+t] = slabBlock{guardSlab(u), start, size, u, a[0]}
		}
	}
	return p
}

// Each block consumes at most one word of A. A column of B may
// straddle a word boundary. Zero bits in A discard any unused tail.
func (p *slabPlan) dot(t *slabBlock, j, col int, stats *slabStats) int {
	words := p.masks.words
	right := p.masks.b[j][col*words:][:words]
	word, off := t.start/64, uint(t.start%64)
	b := right[word]
	b.nonzero >>= off
	b.negative >>= off
	if int(off)+t.size > 64 {
		next := right[word+1]
		b.nonzero |= next.nonzero << (64 - off)
		b.negative |= next.negative << (64 - off)
	}
	stats.dots++
	stats.items += t.size
	shared := t.a.nonzero & b.nonzero
	return bits.OnesCount64(shared) - 2*bits.OnesCount64(shared&(t.a.negative^b.negative))
}

// Only a flagged column of a row scans its blocks again. The top
// digit is recovered by exact division unless the raw value was unsafe.
func (p *slabPlan) revisit(j, col, stride int, blocks []slabBlock, raw, dst []float32, todo uint64, s *slabStats) {
	s.scans++
	for ; todo != 0; todo &= todo - 1 {
		index := bits.TrailingZeros64(todo)
		t := &blocks[index]
		s.visits++
		z := int32(raw[index*stride+col])
		if !t.guard.force() && !t.guard.outside(z+slabBias) {
			continue
		}
		s.alarms++
		old := slabRead(z + slabBias)
		var truth [4]int
		if t.guard.force() {
			s.unsafe++
			for i := range truth {
				truth[i] = p.dot(t, j, col+i*p.h, s)
			}
		} else {
			rem := int(z)
			for i := range 3 {
				v := ((rem + 32) & 63) - 32
				if t.u+oddAbs(v) >= 64 {
					v = p.dot(t, j, col+i*p.h, s)
				}
				truth[i] = v
				rem = (rem - v) >> 6
			}
			truth[3] = rem
		}
		for i, x := range truth {
			if x != old[i] {
				s.changed++
				dst[col+i*p.h] += float32(x - old[i])
			}
		}
	}
}

func slabScalar(col, stride, h int, blocks []slabBlock, raw, dst []float32, flags []int32, indexed bool) bool {
	var total, lo, f int32
	for i := range blocks {
		g := blocks[i].guard
		x := int32(raw[i*stride+col]) + slabBias
		total += x
		lo += x & slabEven
		if g.force() || g.outside(x) {
			if indexed {
				f |= 1 << i
			} else {
				f = 1
			}
		}
	}
	flags[col] = f
	for i, x := range slabFinish(total, lo, len(blocks)) {
		dst[col+i*h] = float32(x)
	}
	return f != 0
}
