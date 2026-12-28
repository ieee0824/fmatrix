package tritcarry

// All three readers use the exact bytes of FringePlan. They differ in
// how many adjacent groups of up to four rows share one read of b.
// At width four all three use a register transpose and indexed dots.
type fringeRead uint8

const (
	readOne fringeRead = iota
	readTwo
	readAll
)

// MulApart reads b again for every group of at most four fringe rows.
func (p *FringePlan) MulApart(dst []int32, b []int8, n int, w []int8) error {
	return p.readFringe(dst, b, n, w, readOne)
}

// MulPairs reads b once for pairs of groups, then handles the residue.
func (p *FringePlan) MulPairs(dst []int32, b []int8, n int, w []int8) error {
	return p.readFringe(dst, b, n, w, readTwo)
}

// MulTogether uses the largest supported single scan of the fringe,
// or two scans when the width-two accumulators would not fit.
func (p *FringePlan) MulTogether(dst []int32, b []int8, n int, w []int8) error {
	return p.readFringe(dst, b, n, w, readAll)
}

// rem <= 17. Only the last group in a scan may be incomplete.
// With n=2, twelve rows occupy 24 vector sums. Eleven would need
// 28 plus four right/temporary and three code registers.
func fringeRun(rem, n int, mode fringeRead) int {
	if mode == readOne {
		return min(rem, 4)
	}
	if mode == readTwo || n == 2 && (rem == 11 || rem > 12) {
		return min(rem, 8)
	}
	return rem
}

func (p *FringePlan) readFringe(dst []int32, b []int8, n int, w []int8, mode fringeRead) error {
	if err := p.startFringe(dst, b, n, w); err != nil {
		return err
	}
	k := p.bulk.k
	at := len(p.bulk.data)
	for i := p.bulk.m; i < p.m; {
		r := fringeRun(p.m-i, n, mode)
		last := at + r*(k/4)
		span := dst[i*n : (i+r)*n : (i+r)*n]
		z := p.data[at:last:last]
		if r <= 4 && n != 4 {
			fringeMul(span, z, b, r, k, n)
		} else if !nativeTogether(span, z, b, r, k, n) {
			for row := 0; row < r; row += 4 {
				t := min(r-row, 4)
				mulFringeGo(span[row*n:(row+t)*n], z[row*(k/4):(row+t)*(k/4)], b, t, k, n)
			}
		}
		i += r
		at = last
	}
	return nil
}
