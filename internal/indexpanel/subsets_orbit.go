//go:build !armprobe

package indexpanel

import (
	"math"
	"math/bits"
)

// An involution on the first width columns preserves the allowed
// suffixes. The paired register updates in the generated program put
// all base orbits first, followed by the additional suffix blocks.
type orbitProgram struct {
	width, cols, anchor, entries int
	xy                           []uint16
	spans                        []orbitSpan
}

type orbitSpan struct{ first, count, z uint16 }

func (u *orbitProgram) enumerate(yield func(i, mask int)) {
	for i, x := range u.xy {
		yield(i, int(x)|u.anchor<<u.width)
	}
	at := len(u.xy)
	for _, s := range u.spans {
		for _, x := range u.xy[s.first : s.first+s.count] {
			yield(at, int(x)|int(s.z)<<u.width)
			at++
		}
	}
}

func orbitIDs(n int) [3]byte {
	switch n {
	case 32:
		return [3]byte{0, 1, 1}
	case 36:
		return [3]byte{2, 3, 3}
	case 40:
		return [3]byte{4, 4, 5}
	}
	panic("unknown transfer layout")
}

// OrbitTables needs only the output slots. The instance stores a
// template selector in addition to the packed indices and column map.
// The binary also holds one shared enumeration per shape, priced
// separately from the per-matrix payload.
type OrbitTables struct {
	base    SubsetTables
	variant byte
}

func (p *OrbitTables) Bytes() int { return p.base.Bytes() + 1 }
func (p *OrbitTables) WorkLen4() int {
	var n int
	for _, id := range orbitIDs(int(p.variant)) {
		n += orbitPrograms[id].entries
	}
	return 2 * n
}

// TryOrbitSubsets uses the same detector and legal masks as the full
// transfer template. With expanded=true we keep the exact same IDs
// and regenerate their values by two table loads per item.
func TryOrbitSubsets(cols []byte, m, k, maxRewrites int, expanded bool) (Product, bool) {
	if maxRewrites < 0 || maxRewrites > m || uint64(m) > math.MaxUint32 || projectionBytes(m, 40) < 0 {
		return nil, false
	}
	live, index, err := activeMap(cols, m, k, 16, 40)
	if err != nil {
		return nil, false
	}
	l := transferPattern(len(live))
	if l.width == 0 {
		return nil, false
	}
	a := projectionInput{cols: cols, m: m, k: k, d: 16}
	order, _ := detectSubsetGroups(a, live, &index)
	if order == nil {
		return nil, false
	}
	q := &OrbitTables{base: SubsetTables{m: m, k: k, degree: 16, pivot: order[l.pivot]}, variant: byte(len(live))}
	p := &q.base
	var table [3]transferCodes
	var bit [256]uint64
	p.width = 3
	for j, id := range orbitIDs(len(live)) {
		u := &orbitPrograms[id]
		part := &p.parts[j]
		block := l.blocks[j]
		for i, x := range block {
			part.cols = append(part.cols, order[x])
			bit[order[x]] = 1 << (16*j + i)
		}
		size := 1 << len(block)
		t := &table[j]
		t.plain = make([]uint16, size)
		if l.moving >= 0 && j > 0 {
			part.cols = append(part.cols, order[l.moving])
			t.extra = make([]uint16, size)
		}
		if expanded {
			part.recipes = make([]uint16, u.entries)
		}
		u.enumerate(func(i, x int) {
			if x < size {
				t.plain[x] = uint16(i + 1)
			} else {
				t.extra[x-size] = uint16(i + 1)
			}
			if expanded {
				part.recipes[i] = halfRecipe(x, u.cols)
			}
		})
		// These six programs already occur in nondecreasing order.
		p.width = max(p.width, 3*bits.Len(uint(u.entries-1))-j)
	}
	ids, ok := l.mapAll(a, p, &table, &bit, maxRewrites)
	if !ok {
		return nil, false
	}
	p.data = make([]byte, projectionBytes(m, p.width))
	for i, t := range ids {
		p.set(i, t)
	}
	if expanded {
		return p, true
	}
	return q, true
}

func (q *OrbitTables) Mul4(dst []int32, b []int8, w []uint32) error {
	if q == nil || q.base.m <= 0 || len(dst) != 4*q.base.m || len(b) != 4*q.base.k || len(w) < q.WorkLen4() {
		return ErrShape
	}
	p := &q.base
	var starts [3]int
	off := 0
	for j, id := range orbitIDs(int(q.variant)) {
		u := &orbitPrograms[id]
		starts[j] = off
		bias := 0
		if j == 0 {
			bias = 16
		}
		work := w[2*off : 2*(off+u.entries)]
		cols := p.parts[j].cols
		if !orbitNative(id, work, b, cols, p.pivot, bias) {
			u.scalar(work, b, cols, p.pivot, bias)
		}
		off += u.entries
	}
	return p.scan(dst, b, w, starts)
}

// Portable check from actual column sums, independent of the generated
// update tree and without heap allocation or a numerical scratch table.
func (u *orbitProgram) scalar(w []uint32, b []int8, cols []byte, pivot byte, bias int) {
	u.enumerate(func(i, mask int) {
		var x quad
		for lane := range 4 {
			x[lane] = int64(bias) * int64(b[4*int(pivot)+lane])
		}
		for mask != 0 {
			j := bits.TrailingZeros(uint(mask))
			mask &= mask - 1
			for lane := range 4 {
				x[lane] += int64(b[4*int(cols[j])+lane]) - int64(b[4*int(pivot)+lane])
			}
		}
		putRoundEntry(w, i, x.lanes())
	})
}
