package blockdot

import (
	"math"

	"fmatrix/colpair"
)

// Shared stores the same two signed weights per 32-bit record as Near.
// Each used input column occupies one halfword, with the option of
// repeating one column in the final halfword.
type Shared struct {
	m, k        int
	pairs       []colpair.Pair
	ends, items []uint32
}

func (a *Shared) Bytes() int   { return 8*len(a.pairs) + 4*(len(a.ends)+len(a.items)) }
func (a *Shared) Records() int { return len(a.items) }
func (a *Shared) WorkLen() int { return len(a.pairs) }

func validShared(src []int8, m, k int) bool {
	return m > 0 && k > 0 && k <= math.MaxInt32/(128*128) && len(src)/k == m && len(src)%k == 0 &&
		uint64(len(src)) <= math.MaxUint32 && m <= (math.MaxInt/4-k-1)/(k+4)
}

// PackShared takes signed row-major data. The high halfword of each
// record addresses a word within a segment of at most 16384 pairs.
func PackShared(src []int8, m, k int, order colpair.Order) (*Shared, error) {
	if !validShared(src, m, k) {
		return nil, ErrShape
	}
	p, err := colpair.Dense(src, m, k, order)
	if err != nil {
		return nil, ErrShape
	}
	return packSharedPlan(src, m, k, p), nil
}

func packSharedPlan(src []int8, m, k int, p colpair.Plan) *Shared {
	return packSharedShift(src, m, k, p, rawPairShift)
}

func packSharedShift(src []int8, m, k int, p colpair.Plan, shift uint) *Shared {
	limit := 1 << (32 - shift)
	a := &Shared{m: m, k: k, pairs: p.Pairs}
	if p.Active == 0 {
		return a
	}
	g := (len(p.Pairs) + limit - 1) / limit
	a.ends = make([]uint32, m*g)
	a.items = make([]uint32, int(p.Records))
	n := 0
	for i := range m {
		row := src[i*k : (i+1)*k]
		for h := range g {
			segment := p.Pairs[h*limit : min((h+1)*limit, len(p.Pairs))]
			n += emitShared(a.items[n:], row, segment, shift)
			a.ends[i*g+h] = uint32(n)
		}
	}
	if n != len(a.items) {
		panic("blockdot: inconsistent shared count")
	}
	return a
}

func scalarShared(dst []uint32, row []int8, pairs []colpair.Pair, offset int, shift uint) int {
	n := 0
	for j, t := range pairs {
		w := uint32(uint8(row[t.First]))
		if t.Second >= 0 {
			w |= uint32(uint8(row[t.Second])) << 8
		}
		if w != 0 {
			dst[n] = uint32(offset+j)<<shift | w
			n++
		}
	}
	return n
}

// Right gathers the changing input into a table shared by every row.
func (a *Shared) Right(x []int8, buf []uint32) error {
	if a == nil || a.k == 0 || len(x) != a.k || len(buf) < len(a.pairs) {
		return ErrShape
	}
	orderedPairs(x, a.pairs, buf)
	return nil
}

func scalarOrdered(x []int8, pairs []colpair.Pair, buf []uint32) {
	for i, q := range pairs {
		w := uint32(uint16(int16(x[q.First])))
		if q.Second >= 0 {
			w |= uint32(uint16(int16(x[q.Second]))) << 16
		}
		buf[i] = w
	}
}

func (a *Shared) Mul(dst []int32, buf []uint32) error {
	if a == nil || a.k == 0 || len(dst) != a.m || len(buf) < len(a.pairs) {
		return ErrShape
	}
	if len(a.items) == 0 {
		clear(dst)
		return nil
	}
	lo := 0
	if len(a.pairs) <= pairEntries {
		for i, v := range a.ends {
			hi := int(v)
			dst[i] = nearRow(a.items[lo:hi], buf)
			lo = hi
		}
		return nil
	}
	g := (len(a.pairs) + pairEntries - 1) / pairEntries
	for i := range dst {
		var sum int32
		for j, v := range a.ends[i*g : (i+1)*g] {
			hi := int(v)
			sum += nearRow(a.items[lo:hi], buf[j*pairEntries:])
			lo = hi
		}
		dst[i] = sum
	}
	return nil
}
