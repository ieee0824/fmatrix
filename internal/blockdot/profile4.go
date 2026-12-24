package blockdot

import "fmatrix/rowspan"

// RowPrice is the variable part of one nonempty row on streamRows4.
// Empty rows cost 16 in total. Add 27 to a nonempty row's Score.
// A dense-only path saves one instruction against the original T.
// A mixed row pays 12 extra, which T already includes.
type RowPrice struct {
	Records int
	Dense   int // contiguous slots, not coefficients
	Score   int
}

func priceDesc(d uint32) RowPrice {
	n := int(uint16(d))
	if d&denseFlag != 0 {
		return RowPrice{Dense: n, Score: 54*(n/8) - 1}
	}
	return RowPrice{Records: n, Score: 38*(n/4) + 11*(n%4)}
}

// Profile4 computes statistics without emitting or retaining a packed row.
// Fields for kernels needing multiple right segments are not populated.
type Profile4 struct {
	Nonzero, Adjacent, NearTwo int
	Pairs                      int
	Ops, Small, Patch          RowPrice
}

// Inspect4 requires a nonempty row. An all-zero row needs no further
// scan. The interval search is optional for a short reuse horizon.
func Inspect4(row []int8, patch bool) Profile4 {
	return inspect4(row, countNonzero(row), patch, false)
}

// Empty4 first checks the ends, then successive chunks. It is only a
// guard for a quick decision. The actual plan owns its own validation.
func Empty4(src []int8) bool {
	if len(src) == 0 {
		return true
	}
	if src[0] != 0 || src[len(src)-1] != 0 {
		return false
	}
	for len(src) > 0 {
		n := min(128, len(src))
		if countNonzero(src[:n]) != 0 {
			return false
		}
		src = src[n:]
	}
	return true
}

// Sample4 reuses recent geometry at short horizons. Equal counts need
// not mean equal positions, so this approximation is confined to pricing.
func Sample4(row []int8, patch bool, recent *[2]Profile4) Profile4 {
	n := countNonzero(row)
	if !patch && recent != nil {
		for i := range recent {
			if recent[i].Nonzero == n {
				return recent[i]
			}
		}
	}
	p := inspect4(row, n, patch, true)
	if !patch && recent != nil {
		recent[1], recent[0] = recent[0], p
	}
	return p
}

func inspect4(row []int8, nonzero int, patch, filter bool) Profile4 {
	k := len(row)
	p := Profile4{Nonzero: nonzero}
	if p.Nonzero == 0 || k > pairEntries {
		return p
	}
	full := p.Nonzero == k
	if full {
		p.Adjacent = (k + 1) / 2
	} else {
		p.Adjacent = nearCount(row, 1)
	}
	if k > 2*sliceSlots {
		return p
	}
	var e extent
	if full {
		if k <= sliceSlots/2 {
			p.NearTwo = p.Adjacent
		}
		e = extent{end: naturalSlots(k), count: 2*(k/4) + min(k%4, 2)}
	} else {
		if k <= sliceSlots/2 {
			p.NearTwo = nearCount(row, 2)
		}
		e = naturalExtent(row)
	}
	p.Pairs = e.count
	n := (naturalSlots(k) + 7) &^ 7
	p.Ops = priceDesc(e.choose(n, false))
	p.Small = priceDesc(e.choose(n, true))
	p.Patch = p.Ops
	if patch && e.count >= 7 && !(full && k%16 == 0) && (!filter || 4*min(p.Adjacent, p.Pairs) <= 3*nonzero) {
		var scan rowspan.Scan
		q := selectSpan(&scan, row, nil, rowspan.Loops)
		p.Patch = RowPrice{Records: q.Exceptions, Dense: q.Length, Score: q.Cost}
		if q.Length != 0 && q.Exceptions == 0 {
			p.Patch.Score--
		}
	}
	return p
}
