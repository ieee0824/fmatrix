//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"math"
)

// PackVerifiedProjection tries a bounded integer chart before the
// unrestricted rational path. The Boolean reports success of the
// first path, independently of the final error.
func PackVerifiedProjection(cols []byte, m, k, d, groups int, compact bool) (*Projection, bool, error) {
	if p, ok := TrySmallProjection(cols, m, k, d, groups, compact); ok {
		return p, true, nil
	}
	p, err := PackProjection(cols, m, k, d, groups, compact)
	return p, false, err
}

// PackProjection accepts sorted, strictly increasing byte positions,
// d per row. A usable plan has affine dimension at most 32 and at most
// 16 independent bits in each table. Compact plans use q bits per row.
// A constant matrix does not need any row bits.
func PackProjection(cols []byte, m, k, d, groups int, compact bool) (*Projection, error) {
	if !validColumns(cols, m, k, d) {
		return nil, ErrShape
	}
	return projectionInput{m: m, k: k, d: d, cols: cols}.pack(groups, compact)
}

// PackProjectionCSR additionally permits varying row degrees, including
// empty rows. Offsets is the m+1 slice of boundaries in cols.
func PackProjectionCSR(cols []byte, offsets []int, k, groups int, compact bool) (*Projection, error) {
	m := len(offsets) - 1
	if m < 1 || m > math.MaxInt/32 || k < 1 || k > 256 || offsets[0] != 0 || offsets[m] != len(cols) {
		return nil, ErrShape
	}
	for i := 0; i < m; i++ {
		lo, hi := offsets[i], offsets[i+1]
		if hi < lo || hi > len(cols) || hi-lo > k {
			return nil, ErrShape
		}
		prev := -1
		for _, x := range cols[lo:hi] {
			if int(x) <= prev || int(x) >= k {
				return nil, ErrShape
			}
			prev = int(x)
		}
	}
	return projectionInput{m: m, k: k, d: -1, cols: cols, offsets: offsets}.pack(groups, compact)
}

func (a projectionInput) pack(g int, compact bool) (*Projection, error) {
	if g < 1 || g > 5 {
		return nil, ErrShape
	}
	c, err := a.fit()
	if err != nil || len(c.free) > 16*g {
		return nil, ErrShape
	}
	q := len(c.free)
	p := &Projection{m: a.m, k: a.k, rank: q, groups: min(g, q), offsets: make([]uint16, q+2)}
	forms := append(c.basis, c.offset())
	nnz := 0
	for _, r := range forms {
		for _, x := range c.active {
			if r[x].Sign() != 0 {
				nnz++
			}
		}
	}
	// Zero residues are harmless and still counted as stored terms.
	p.terms = make([]projectionTerm, 0, nnz)
	for i, r := range forms {
		for _, x := range c.active {
			if r[x].Sign() != 0 {
				p.terms = append(p.terms, projectionTerm{uint16(x), projectionResidue(&r[x])})
			}
		}
		p.offsets[i+1] = uint16(len(p.terms))
	}
	if q == 0 {
		return p, nil
	}
	var selectBit [256]uint32
	for i, j := range c.free {
		selectBit[j] = 1 << i
	}
	if compact {
		size := projectionBytes(a.m, q)
		if size < 0 {
			return nil, ErrShape
		}
		p.bits = make([]byte, size)
	} else {
		p.words = make([]uint32, a.m)
	}
	at, shift := 0, 0
	var acc uint64
	for i := range a.m {
		var v uint32
		for _, x := range a.row(i) {
			v |= selectBit[x]
		}
		if !compact {
			p.words[i] = v
			continue
		}
		acc |= uint64(v) << shift
		shift += q
		if shift >= 32 {
			binary.LittleEndian.PutUint32(p.bits[at:], uint32(acc))
			shift -= 32
			at += 4
			acc >>= 32
		}
	}
	for ; at < len(p.bits); at++ {
		p.bits[at] = byte(acc)
		acc >>= 8
	}
	return p, nil
}
