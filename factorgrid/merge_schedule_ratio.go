package factorgrid

import "math/bits"

// Each intermediate denominator is at most the product of used
// widths, below d. The last fraction has denominator below d² and
// numerator below (2 ceil(log2 d)+1)d². d<=linearMax<=2^28.
type levelFraction struct{ n, r uint64 }

func (a levelFraction) less(b levelFraction) bool {
	h, l := bits.Mul64(a.n, b.r)
	p, q := bits.Mul64(b.n, a.r)
	return h < p || h == p && l < q
}

func (a levelFraction) update(b int) levelFraction {
	if b == 2 {
		return a
	}
	q := uint64((b - 1) / 2)
	if b&1 == 1 || a.n*q >= a.r {
		return levelFraction{1, q}
	}
	return levelFraction{a.n + a.r, (q + 1) * a.r}
}

type levelExposure struct {
	g    uint64
	c, z levelFraction
}

func firstExposure() levelExposure {
	return levelExposure{2, levelFraction{1, 1}, levelFraction{1, 1}}
}

// A full group has width b. The rightmost group has t children.
func (x levelExposure) join(b, t int) levelExposure {
	x.g += uint64(min(b-1, 2))
	x.c = x.c.update(b)
	if t == 1 || t == 2 && b > 2 {
		x.z = levelFraction{1, 1}
	} else {
		x.z = x.z.update(t)
	}
	return x
}

func (x levelExposure) root(m int) levelFraction {
	g, c, z := x.g+1, x.c, x.z
	if m == 2 {
		return levelFraction{g*c.r - c.n, c.r}
	}
	b := uint64(m)
	k, j := (b-1)/2, b/2
	a := levelFraction{0, 1}
	take := func(n, r uint64) {
		v := levelFraction{n, r}
		if a.less(v) {
			a = v
		}
	}
	if k >= 2 {
		take(2*k-3, k)
	}
	if b%2 == 0 {
		take((2*j-3)*c.r-c.n, j*c.r)
	}
	top, loss := (b-2)*c.r*z.r, c.n*z.r+z.n*c.r
	if top > loss {
		take(top-loss, (j+1)*c.r*z.r)
	}
	a.n += g * a.r
	return a
}

// MergeScheduleWorstRatio is the sharp worst-case addition ratio of an
// explicit schedule before rotations or transposition. Widths are given
// bottom up and end as soon as one group remains. The fraction need
// not be reduced. This is a supremum allowing arbitrary output counts
// and coefficient alphabets, with the active leaf order held fixed.
func MergeScheduleWorstRatio(active int, widths []int) (num, den uint64, err error) {
	if active < 0 || active > linearMax {
		return 0, 0, ErrShape
	}
	if active < 2 && len(widths) == 0 {
		return 1, 1, nil
	}
	d, x := active, firstExposure()
	for i, b := range widths {
		if b < 2 || d < 2 {
			return 0, 0, ErrShape
		}
		if b >= d {
			if i+1 < len(widths) {
				return 0, 0, ErrShape
			}
			if i == 0 {
				return 1, 1, nil
			}
			a := x.root(d)
			return a.n, a.r, nil
		}
		if i != 0 {
			x = x.join(b, 1+(d-1)%b)
		}
		d = 1 + (d-1)/b
	}
	return 0, 0, ErrShape
}
