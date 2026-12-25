package blockdot

import (
	"math"

	"fmatrix/colpair"
)

// Slice4 keeps a single right table. Within each row and 64 KiB table
// segment, a descriptor selects either indexed pairs or a contiguous
// slice of weights with implicit positions. No output is accumulated
// across separate calls and no row is decoded into a temporary array.
type Slice4 struct {
	m, k, slots, stride int
	pairs               []colpair.Pair
	desc, sparse        []uint32
	dense               []int8
}

// Descriptors are consumed in order. The low half is the number of
// sparse words, or (with the sign bit set) the number of dense pairs.
// Dense data starts at the table position in bits 16..27.
const denseFlag uint32 = 1 << 31
const sliceSlots = segmentWords / 4

type extent struct{ first, end, count int }

func (e extent) choose(padded int, space bool) uint32 {
	if e.count == 0 {
		return 0
	}
	g := (e.end - e.first + 7) / 8
	n := 8 * g
	sparseCost := 38*(e.count/4) + 11*(e.count%4)
	denseCost := 54 * g
	chooseDense := denseCost < sparseCost
	if space {
		if 4*g != e.count {
			chooseDense = 4*g < e.count
		}
	} else if denseCost == sparseCost {
		chooseDense = 4*g < e.count
	}
	if !chooseDense {
		return uint32(e.count)
	}
	start := min(e.first, padded-n)
	return denseFlag | uint32(start)<<16 | uint32(n)
}

// The dense kernel pairs bytes 0,2 and 1,3. Use complete groups of
// four for the endpoints, so a dense slice is just a contiguous copy.
func scalarNaturalExtent(row []int8) extent {
	e := extent{first: sliceSlots}
	for j := 0; j < len(row); j += 4 {
		n := 0
		if row[j] != 0 || j+2 < len(row) && row[j+2] != 0 {
			n++
		}
		if j+1 < len(row) && row[j+1] != 0 || j+3 < len(row) && row[j+3] != 0 {
			n++
		}
		if n != 0 {
			e.count += n
			e.first = min(e.first, j/2)
			e.end = j/2 + 2
		}
	}
	return e
}

func pairWeight(row []int8, pair colpair.Pair) uint32 {
	w := uint32(uint8(row[pair.First]))
	if pair.Second >= 0 {
		w |= uint32(uint8(row[pair.Second])) << 8
	}
	return w
}
func sharedExtent(row []int8, pairs []colpair.Pair) extent {
	e := extent{first: sliceSlots}
	for j, p := range pairs {
		if pairWeight(row, p) != 0 {
			e.count++
			e.first = min(e.first, j)
			e.end = j + 1
		}
	}
	return e
}

func scalarNaturalEmit(dst []uint32, row []int8) int {
	count := 0
	for j := 0; j < len(row); j += 4 {
		for t := j; t < min(j+2, len(row)); t++ {
			w := uint32(uint8(row[t]))
			if t+2 < len(row) {
				w |= uint32(uint8(row[t+2])) << 8
			}
			if w != 0 {
				dst[count] = uint32(j/2+(t-j))<<panelPairShift | w
				count++
			}
		}
	}
	return count
}

// Inverse of the register layout used by densePanel. dst starts
// zeroed, including any right-hand padding past the last real pair.
func scatterDense(dst, row []int8, pairs []colpair.Pair) {
	for j, p := range pairs {
		at := 4*(j/2) + (j & 1)
		dst[at] = row[p.First]
		if p.Second >= 0 {
			dst[at+2] = row[p.Second]
		}
	}
}

// PackSlice4 consumes row-major signed bytes. Use Refine to build a
// common permutation of the active columns. Without it no position
// map is retained. space favors fewer left bytes over fewer ARM loops.
func PackSlice4(src []int8, m, k int, refine, space bool) (*Slice4, error) {
	if !validShared(src, m, k) || !panelShape(m, k) || m > (math.MaxInt/4-k-1)/(k+16) {
		return nil, ErrShape
	}
	a := &Slice4{m: m, k: k, slots: (k + 1) / 2}
	if refine {
		p, err := colpair.Dense(src, m, k, colpair.Refine)
		if err != nil {
			return nil, ErrShape
		}
		a.pairs = p.Pairs
		a.slots = len(p.Pairs)
	}
	a.stride = (a.slots + 7) &^ 7
	g := (a.slots + sliceSlots - 1) / sliceSlots
	a.desc = make([]uint32, m*g)
	nSparse, nDense := 0, 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for h := range g {
			base := h * sliceSlots
			var e extent
			if refine {
				e = sharedExtent(row, a.pairs[base:min(base+sliceSlots, a.slots)])
			} else {
				e = naturalExtent(row[2*base : min(2*(base+sliceSlots), k)])
			}
			d := e.choose(min(a.stride-base, sliceSlots), space)
			a.desc[i*g+h] = d
			if d&denseFlag != 0 {
				nDense += 2 * int(uint16(d))
			} else {
				nSparse += int(d)
			}
		}
	}
	if nSparse+nDense == 0 {
		a.stride = 0
		return a, nil
	}
	a.sparse = make([]uint32, nSparse)
	a.dense = make([]int8, nDense)
	s, w := 0, 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for h, d := range a.desc[i*g : (i+1)*g] {
			if d == 0 {
				continue
			}
			base := h * sliceSlots
			n := int(uint16(d))
			if d&denseFlag != 0 {
				start := base + int((d&^denseFlag)>>16)
				dst := a.dense[w : w+2*n]
				if refine {
					scatterDense(dst, row, a.pairs[start:min(start+n, a.slots)])
				} else {
					copy(dst, row[2*start:min(k, 2*(start+n))])
				}
				w += 2 * n
				continue
			}
			var used int
			if refine {
				used = emitShared(a.sparse[s:s+n], row, a.pairs[base:min(base+sliceSlots, a.slots)], panelPairShift)
			} else {
				used = naturalEmit(a.sparse[s:s+n], row[2*base:min(2*(base+sliceSlots), k)])
			}
			if used != n {
				panic("blockdot: inconsistent row slice count")
			}
			s += n
		}
	}
	return a, nil
}

func (a *Slice4) Bytes() int { return 8*len(a.pairs) + 4*(len(a.desc)+len(a.sparse)) + len(a.dense) }
func (a *Slice4) WorkLen4() int {
	if len(a.pairs) == 0 {
		return naturalWords4(2 * a.stride)
	}
	return 4 * a.stride
}
func (a *Slice4) SparseRecords() int { return len(a.sparse) }
func (a *Slice4) DensePairs() int    { return len(a.dense) / 2 }
func (a *Slice4) DenseSegments() int {
	n := 0
	for _, d := range a.desc {
		if d&denseFlag != 0 {
			n++
		}
	}
	return n
}

func (a *Slice4) Right4(b []int8, buf []uint32) error {
	if a == nil || a.k == 0 || len(b) != 4*a.k || len(buf) < a.WorkLen4() {
		return ErrShape
	}
	if a.stride == 0 {
		return nil
	}
	buf = buf[:a.WorkLen4()]
	if len(a.pairs) == 0 {
		naturalRight4(b, buf, true)
	} else {
		gatherPanel(b, a.pairs, buf)
		clear(buf[4*a.slots:])
	}
	return nil
}

func (a *Slice4) Mul4(dst []int32, buf []uint32) error {
	if a == nil || a.m == 0 || len(dst) != 4*a.m || len(buf) < a.WorkLen4() {
		return ErrShape
	}
	if a.stride == 0 {
		clear(dst)
		return nil
	}
	s, w := 0, 0
	if a.stream(dst, buf, nil) {
		return nil
	}
	if len(a.desc) == a.m {
		for i, d := range a.desc {
			n := int(uint16(d))
			if d&denseFlag != 0 {
				start := int((d &^ denseFlag) >> 16)
				densePanel(a.dense[w:w+2*n], buf[4*start:]).put(dst, i)
				w += 2 * n
			} else {
				offsetPanel(a.sparse[s:s+n], buf, false).put(dst, i)
				s += n
			}
		}
		return nil
	}
	g := len(a.desc) / a.m
	for i := range a.m {
		var sum lanes
		for h, d := range a.desc[i*g : (i+1)*g] {
			if d == 0 {
				continue
			}
			n := int(uint16(d))
			if d&denseFlag != 0 {
				start := h*sliceSlots + int((d&^denseFlag)>>16)
				sum.add(densePanel(a.dense[w:w+2*n], buf[4*start:]))
				w += 2 * n
			} else {
				sum.add(offsetPanel(a.sparse[s:s+n], buf[h*segmentWords:], false))
				s += n
			}
		}
		sum.put(dst, i)
	}
	return nil
}
