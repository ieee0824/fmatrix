package mixedrank

import (
	"encoding/binary"
	"slices"
	"unsafe"
)

// Grouped evaluates proportional copies of a sparse interpolation
// column once. A two-stage reduction is transposed on column jobs.
type Grouped struct{ grouped[uint16] }
type GroupedInteger struct{ grouped[int64] }
type grouped[T value] struct {
	sparse[T]
	extra multiples[T]
}
type multiples[T value] struct {
	start, ids []int
	ratio      []T
}

// Grouped merges directions in the already computed coordinates.
// Support sizes 0 and 1 have no net saving and need no indirection.
func (p *Matrix) Grouped() *Grouped { return &Grouped{mergeColumns(prune(&p.program), false)} }

// Grouped merges only identities that also hold between the lifted
// integer coefficients. Fractions stay in the original program.
func (p *Integer) Grouped() *GroupedInteger {
	return &GroupedInteger{mergeColumns(prune(&p.program), true)}
}

func (p *grouped[T]) RetainedBytes() uint64 {
	var v T
	return p.sparse.RetainedBytes() + uint64(unsafe.Sizeof(p.extra)) +
		uint64(unsafe.Sizeof(int(0)))*(uint64(cap(p.extra.start))+uint64(cap(p.extra.ids))) +
		uint64(unsafe.Sizeof(v))*uint64(cap(p.extra.ratio))
}
func (p *grouped[T]) Multiplies() int { return len(p.coeff) + len(p.extra.ratio) }
func (p *grouped[T]) Additions() int  { return p.Multiplies() - p.active }

// Merged counts interpolation vectors evaluated from another one.
func (p *grouped[T]) Merged() int { return len(p.extra.ids) }

type groupCopy[T value] struct {
	id    int
	scale T
}

type location struct {
	index, offset int
	leading       uint16
}

func asField[T value](x T) uint16 {
	y := int64(x) % Prime
	if y < 0 {
		y += Prime
	}
	return uint16(y)
}

// Build an exact projective key, including pivot indices. The lifted
// coefficients of a non-pivot reduce to the same nonzero residues.
func direction[T value](buf []byte, piv []uint32, w []T) ([]byte, uint16) {
	first := asField(w[0])
	scale := inverse(first)
	key := buf[:0]
	for i, k := range piv {
		key = binary.LittleEndian.AppendUint32(key, k)
		key = binary.LittleEndian.AppendUint16(key, mult(asField(w[i]), scale))
	}
	return key, first
}

func matchesLift[T value](rep, w []T, f int64) bool {
	for j, x := range w {
		if int64(rep[j])*f != int64(x) {
			return false
		}
	}
	return true
}

func mergeColumns[T value](src sparse[T], integer bool) grouped[T] {
	drop := make([]bool, len(src.indices))
	members := make(map[int][]groupCopy[T])
	seen := make(map[string]location)
	var buf []byte
	removed, saved := 0, 0
	for _, j := range src.jobs {
		clear(seen)
		base := j.coeff + j.r*j.dim
		at := src.end[j.indices+j.r-1]
		for index := j.indices + j.r; index < j.indices+j.d; index++ {
			lo, hi := src.end[index-1], src.end[index]
			if hi-lo <= 1 {
				continue
			}
			pos := base + lo - at
			weights := src.coeff[pos:][:hi-lo]
			var first uint16
			buf, first = direction(buf, src.pivot[lo:hi], weights)
			h, ok := seen[string(buf)]
			if !ok {
				seen[string(buf)] = location{index, pos, first}
				continue
			}
			factor := mult(first, inverse(h.leading))
			scale := T(factor)
			if integer {
				f := lift(factor)
				if !matchesLift(src.coeff[h.offset:][:hi-lo], weights, f) {
					continue
				}
				scale = T(f)
			}
			members[h.index] = append(members[h.index], groupCopy[T]{src.indices[index], scale})
			drop[index] = true
			removed++
			saved += hi - lo
		}
	}
	if removed == 0 {
		return grouped[T]{sparse: src}
	}

	// Keep original first-write flags: a job has distinct destinations,
	// and restoring its copies never changes which job contributes first.
	p := grouped[T]{}
	p.shape, p.peak, p.full, p.active = src.shape, src.peak, src.full, src.active
	p.jobs = slices.Clone(src.jobs)
	p.coeff = make([]T, 0, len(src.coeff)-saved)
	p.indices = make([]int, 0, len(src.indices)-removed)
	p.end = make([]int, 0, cap(p.indices))
	p.pivot = make([]uint32, 0, len(src.pivot)-saved)
	p.extra.start = make([]int, 1, cap(p.indices)+1)
	p.extra.ids = make([]int, 0, removed)
	p.extra.ratio = make([]T, 0, removed)
	for q, j := range src.jobs {
		dst := &p.jobs[q]
		dst.coeff, dst.indices, dst.d = len(p.coeff), len(p.indices), 0
		p.coeff = append(p.coeff, src.coeff[j.coeff:][:j.r*j.dim]...)
		off := j.coeff + j.r*j.dim
		lo := src.end[j.indices]
		for index := j.indices; index < j.indices+j.d; index++ {
			hi := src.end[index]
			if !drop[index] {
				dst.d++
				p.indices = append(p.indices, src.indices[index])
				p.pivot = append(p.pivot, src.pivot[lo:hi]...)
				p.end = append(p.end, len(p.pivot))
				p.coeff = append(p.coeff, src.coeff[off:][:hi-lo]...)
				for _, m := range members[index] {
					p.extra.ids = append(p.extra.ids, m.id)
					p.extra.ratio = append(p.extra.ratio, m.scale)
				}
				p.extra.start = append(p.extra.start, len(p.extra.ids))
			}
			off += hi - lo
			lo = hi
		}
	}
	return p
}

func (p *grouped[T]) copies() *multiples[T] {
	if p.Merged() == 0 {
		return nil
	}
	return &p.extra
}

// Exact field multiplication uses a wide accumulator per output for
// one column. All dot products contain at most Cols terms. With 16-bit
// residues and dimensions <= MaxInt32 these fit in uint64. Intermediate
// pivot results are reduced before the second contraction.
func (a *Grouped) WorkLen() int {
	if a == nil {
		return 0
	}
	return a.shape.Rows + a.peak
}
func (a *GroupedInteger) WorkLen() int {
	if a == nil {
		return 0
	}
	return a.peak
}

// Mul computes a field product. The same work slice covers every right column.
func (p *Grouped) Mul(dst, b []uint16, n int, work []uint64) error {
	if p == nil || !p.sizes(len(dst), len(b), n) || len(work) < p.WorkLen() {
		return ErrWork
	}
	return sparseField(&p.sparse, dst, b, n, work, p.copies())
}

// Mul computes the product modulo 2^64. Do not alias input, output or work.
func (p *GroupedInteger) Mul(dst, b []int64, n int, work []int64) error {
	if p == nil || !p.sizes(len(dst), len(b), n) || len(work) < p.WorkLen() {
		return ErrWork
	}
	return sparseInt(&p.sparse, dst, b, n, work, p.copies())
}
