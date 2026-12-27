//go:build !armprobe

package indexpanel

// Wrapped shares the same left encoding and table sizes as Half6.
// Arithmetic modulo 2^48-1 turns complementing a group into exact
// negation. The optional center removes the fold from table generation.
type Wrapped struct {
	pivot    *Pivot
	centered bool
}

func PackWrapped(cols []byte, m, k, d, groups int, centered bool) (*Wrapped, error) {
	if d != 16 {
		return nil, ErrShape
	}
	p, err := PackPivot(cols, m, k, d, groups, Half6)
	if err != nil || (len(p.mask.positions) != 28 && len(p.mask.positions) != 32) {
		return nil, ErrShape
	}
	return &Wrapped{pivot: p, centered: centered}, nil
}

func (p *Wrapped) Bytes() int    { return p.pivot.Bytes() }
func (p *Wrapped) WorkLen4() int { return p.pivot.WorkLen4() }

const (
	wrapM   int64 = 1<<48 - 1
	wrapU   int64 = 1 + 1<<12 + 1<<24 + 1<<36
	wrapMid int64 = 1 << 47
)

// For -M <= s <= 2M this is a residue in [0,M]. Both endpoints
// represent zero. The second step in canonical48 handles arbitrary s.
func fold48(s int64) int64      { return (s + (s >> 48)) & wrapM }
func canonical48(s int64) int64 { return fold48((s & wrapM) + (s >> 48)) }

func wrapDouble(w []uint32, base, n int, delta int64) {
	start, size := 3*(base/2), 3*(n/2)
	src, dst := w[start:start+size], w[start+size:start+2*size]
	for j := 0; j < size; j += 3 {
		pair := (*[3]uint32)(src[j:])
		a := int64(pair[0]) | int64(pair[1]&65535)<<32
		b := int64(pair[1]>>16) | int64(pair[2])<<16
		phasePair((*[3]uint32)(dst[j:]), uint64(fold48(a+delta)), uint64(fold48(b+delta)))
	}
}

func fillWrapped(w []uint32, base int, seed int64, x []int64, centered bool) {
	// Groups have at least one independently selected bit. Represent
	// adjacent entries with exactly three words, including the last pair.
	start := (*[3]uint32)(w[3*(base/2):])
	if centered {
		phasePair(start, uint64(seed), uint64(seed+x[0]))
		for j := 1; j < len(x); j++ {
			phaseDouble(w, base, 1<<j, uint64(x[j]))
		}
	} else {
		a := canonical48(seed)
		phasePair(start, uint64(a), uint64(fold48(a+x[0])))
		for j := 1; j < len(x); j++ {
			wrapDouble(w, base, 1<<j, x[j])
		}
	}
}

// 'adjust' is per product, not per row. With the dynamic center the
// unsigned value in each entry may be biased by Q/2, Q=2^48.
type wrapState struct {
	adjust         [5]int64
	delta          int64
	starts, widths [5]int
}

func (p *Wrapped) tables(b []int8, w []uint32, state *wrapState) {
	u := p.pivot.mask
	n, g := len(u.positions), u.groups
	anchor := phaseInput(b[4*int(u.positions[n-1]):], 0)
	var x [31]int64
	var totals [5]int64
	at := 0
	for j := range g {
		width := (n + j) / g
		if j == g-1 {
			width--
		}
		for h := at; h < at+width; h++ {
			x[h] = phaseInput(b[4*int(u.positions[h]):], 0) - anchor
			totals[j] += x[h]
		}
		at += width
	}
	// Twice the sum of the anchor seed and all signed-group centers.
	doubled := 32 * anchor
	for j := 0; j < g-1; j++ {
		doubled += totals[j]
	}
	bias := 2052 * wrapU
	if p.centered {
		// Pad the active positions to 32 by repeating the anchor.
		// W is half their packed sum. The possible final unshifted sums
		// and anchor-table values are within 2040*U of W.
		twiceW := doubled + totals[g-1]
		top := 2046 - (twiceW >> 37)
		bias += (top - 2052) << 36
	}
	state.delta = bias - phaseBias
	at, base := 0, 0
	for j := range g {
		width := (n + j) / g
		take := width - 1
		// D starts at -T/2 modulo M. P starts at C + doubled/2.
		t := totals[j]
		seed := ((-t) >> 1) + (t&1)*wrapMid
		adjust := (1 - (t & 1)) * wrapMid
		if j == g-1 {
			seed = bias + ((doubled + 1) >> 1) - (doubled&1)*wrapMid
			adjust = (doubled & 1) * wrapMid
		}
		if !p.centered {
			adjust = 0
		}
		state.adjust[j] = adjust
		state.starts[j], state.widths[j] = base, take
		fillWrapped(w, base, seed+adjust, x[at:at+take], p.centered)
		base += 1 << take
		at += width
	}
}

func (p *Wrapped) Mul4(dst []int32, b []int8, w []uint32) error {
	if p == nil || p.pivot == nil || len(dst) != 4*len(p.pivot.mask.words) || len(b) != 4*p.pivot.mask.k || len(w) < p.WorkLen4() {
		return ErrShape
	}
	var state wrapState
	p.tables(b, w, &state)
	u := p.pivot.mask
	if !wrappedNative(dst, u, w, &state, p.centered) {
		wrappedGo(dst, u, w, &state)
	}
	return nil
}

func wrappedGo(dst []int32, u *Union, w []uint32, s *wrapState) {
	for i, word := range u.words {
		var z int64
		for j := range u.groups {
			width := s.widths[j]
			index := int(word & ((1 << width) - 1))
			term := (phaseGet(w, s.starts[j]+index) & wrapM) - s.adjust[j]
			if j != u.groups-1 && word>>width&1 != 0 {
				term = -term
			}
			z += term
			word >>= width + 1
		}
		// No division. z=y+k*M with |k|<=5, and y stays away
		// from 0 and M by more than 5. Thus z>>48 == k.
		phaseOutput(dst, i, z+(z>>48)-s.delta)
	}
}
