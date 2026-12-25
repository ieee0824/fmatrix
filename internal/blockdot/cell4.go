package blockdot

// Cell4 owns an unchanged set of dense intervals and a single order for
// the two pairs in each aligned four-coefficient cell. A nil order means
// that all of the alternatives retained at least as many bytes.
type Cell4 struct {
	p     *Patch4
	order cellOrder
}

func (a *Cell4) Bytes() int          { return a.p.Bytes() + a.OrderBytes() }
func (a *Cell4) OrderBytes() int     { return len(a.order.codes) }
func (a *Cell4) WorkLen4() int       { return a.p.WorkLen4() }
func (a *Cell4) SparseRecords() int  { return a.p.SparseRecords() }
func (a *Cell4) DensePairs() int     { return a.p.DensePairs() }
func (a *Cell4) DenseSegments() int  { return a.p.DenseSegments() }
func (a *Cell4) MixedSegments() int  { return a.p.MixedSegments() }
func (a *Cell4) SecondSegments() int { return a.p.SecondSegments() }
func (a *Cell4) ExtraRanges() int    { return a.p.ExtraRanges() }

func cellWinner(v [3]int) byte {
	var winner byte
	if v[1] > v[winner] {
		winner = 1
	}
	if v[2] > v[winner] {
		winner = 2
	}
	return winner
}

// cellSaving counts records eliminated by a single level of the grouping
// hierarchy. Ties keep the original order, then the smaller code.
func cellSaving(hist [][3]int, shift uint, codes []byte) int {
	saved := 0
	span := 1 << shift
	for i := 0; i < len(hist); i += span {
		var v [3]int
		for _, x := range hist[i:min(i+span, len(hist))] {
			v[0] += x[0]
			v[1] += x[1]
			v[2] += x[2]
		}
		winner := cellWinner(v)
		saved += v[winner] - v[0]
		if codes != nil {
			codes[i>>shift] = winner
		}
	}
	return saved
}

// PackCell4 minimizes storage over natural order and three ways of
// sharing matchings, for exactly the cuts of an ordinary local chain.
// No full m*k permutation of the input is materialized.
func PackCell4(src []int8, m, k int) (*Cell4, error) {
	p, err := PackChain4(src, m, k, false, false)
	if err != nil {
		return nil, err
	}
	a := &Cell4{p: p}
	if len(p.sparse) < 2 {
		return a, nil
	}
	hist := make([][3]int, (k+3)/4)
	a.order.walkCells(p, hist, nil)
	best, saved, tagCount := 0, 0, 0
	for _, shift := range [...]uint{16, 2, 0} {
		n := 1 + ((len(hist) - 1) >> shift)
		s := cellSaving(hist, shift, nil)
		if gain := 4*s - n; gain > best {
			best, saved, tagCount = gain, s, n
			a.order.shift = shift
		}
	}
	if best == 0 {
		return a, nil
	}
	a.order.codes = make([]byte, tagCount)
	cellSaving(hist, a.order.shift, a.order.codes)
	dst := make([]uint32, len(p.sparse)-saved)
	a.order.walkCells(p, nil, dst)
	p.sparse = dst
	return a, nil
}

func (a *Cell4) Mul4(dst []int32, b []int8, w []uint32) error {
	if a == nil || a.p == nil || len(dst) != 4*a.p.m || len(b) != 4*a.p.k || len(w) < a.WorkLen4() {
		return ErrShape
	}
	w = w[:a.WorkLen4()]
	if len(a.order.codes) == 0 {
		if err := a.p.Right4(b, w); err != nil {
			return err
		}
		return a.p.Mul4(dst, w)
	}
	return a.ordered(dst, b, w)
}

// right16 materializes signed pairs directly in the portable table. The
// last cell may be partial: permute its zero padding with the other rows.
func (q cellOrder) right16(b []int8, w []uint32, start int) {
	clear(w[start*8:])
	for i := start; 16*i < len(b); i++ {
		code := q.code(i)
		for j := range min(4, len(b)/4-4*i) {
			pos := j
			if code == 1 && (j == 1 || j == 2) {
				pos = 3 - j
			}
			if code == 2 && (j == 2 || j == 3) {
				pos = 5 - j
			}
			for c := range 4 {
				x := uint32(uint16(int16(b[16*i+4*j+c])))
				w[8*i+4*(pos&1)+c] |= x << (16 * (pos >> 1))
			}
		}
	}
}
