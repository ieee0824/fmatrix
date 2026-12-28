package tritfew

import "fmatrix/internal/tritone"

// Reader owns a reusable ternary left for successive single columns.
type Reader interface {
	Bytes() int
	BackingBytes() int
	WorkLen1() int
	Mul1(dst []int32, b []int8, w []uint32) error
}

// A sample uses equal-weight strata midpoints. Products are never
// involved. Accumulate exact rational estimates in units of 1/r rows.
type score struct {
	shortBytes, gain, savedBytes, rows, terms int
	table                                     bool
}

func estimate(a []int8, m, r int) (score, error) {
	var s score
	for i := range r {
		j := i
		if r < m {
			j = (2*i + 1) * m / (2 * r)
		}
		n, p, h := count(a[128*j:128*j+128], true)
		if n < 0 {
			return score{}, ErrTrit
		}
		t := n + p
		s.terms += t
		switch {
		case t <= 30:
			s.shortBytes += 2 + t
			s.rows += 10 + 3*t
			if benefit(t, h) {
				s.gain += 3*(t-h) - 38
				s.savedBytes += t - h - 2
			}
		case h <= 28:
			s.table = true
			s.shortBytes += 4 + h
			s.rows += 48 + 3*h
		default:
			s.table = true
			s.shortBytes += 32
			s.rows += 183
		}
	}
	return s, nil
}

// Rank with a single table charge, even when the sample is small.
// Cancel the denominator for a full census. This keeps all products
// in signed 32-bit range on ARM even with 4096 rows of dense records.
func (s score) rank(m, r int) (one, few int, promote bool) {
	scale, den := m, r
	if m == r {
		scale, den = 1, 1
	}
	one = (876 + 166*m) * den
	if s.terms == 128*r {
		one = (953 + 83*m) * den
	}
	promote = s.gain > 0 && (s.table || scale*s.gain >= 870*den)
	few = 8*den + scale*s.rows
	if promote {
		few -= scale * s.gain
	}
	if promote || s.table {
		few += 870 * den
	}
	return
}

// Choose minimizes the A32 kernel instruction model over PackOptimal
// and tritone without materializing the losing stream. Break ties in
// favor of fewer bytes. Full validation includes every coefficient.
func Choose(a []int8, m int) (Reader, error) {
	if m < 1 || m > 4096 || len(a) != 128*m {
		return nil, ErrShape
	}
	s, err := estimate(a, m, m)
	if err != nil {
		return nil, err
	}
	one, few, promote := s.rank(m, m)
	size := s.shortBytes
	if promote {
		size -= s.savedBytes
	}
	if one < few || one == few && size == 32*m {
		return tritone.Pack(a, m)
	}
	data := make([]byte, size)
	if !put(data, a, m, promote) {
		return nil, ErrShape
	}
	return &Plan{data: data, m: m, table: s.table || promote}, nil
}

// Sample predicts one of the same two readers from at most eight
// rows. Each chosen packer checks every digit and guarantees the cap.
// Unlike Choose, it need not minimize the model price.
func Sample(a []int8, m int) (Reader, error) {
	if m < 1 || m > 4096 || len(a) != 128*m {
		return nil, ErrShape
	}
	if m <= 8 {
		return Choose(a, m)
	}
	s, err := estimate(a, m, 8)
	if err != nil {
		return nil, err
	}
	one, few, _ := s.rank(m, 8)
	if one <= few {
		p, err := tritone.Pack(a, m)
		if err != nil {
			return nil, ErrTrit
		}
		return p, nil
	}
	p, err := PackOptimal(a, m)
	if err != nil {
		return nil, err
	}
	return p, nil
}
