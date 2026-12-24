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
	k := len(row)
	p := Profile4{Nonzero: countNonzero(row)}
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
	if patch && e.count >= 7 && !(full && k%16 == 0) {
		var scan rowspan.Scan
		q := selectSpan(&scan, row, nil, rowspan.Loops)
		p.Patch = RowPrice{Records: q.Exceptions, Dense: q.Length, Score: q.Cost}
		if q.Length != 0 && q.Exceptions == 0 {
			p.Patch.Score--
		}
	}
	return p
}
