package factorgrid

import "math/bits"

// A complete column family is permuted by every exchange of two
// row labels. The unscaled ratio set of those rows is closed under
// reciprocation. Its minimum times its maximum is one even if the
// physical copies have different multiplicities.
type leveled struct {
	view
	rowscale, colscale []uint64
}

func (z leveled) cell(i, j int) uint64 { return z.at(i, j) / z.rowscale[i] / z.colscale[j] }

// Take the exact square root of lo*hi as a positive reduced
// fraction. All factors are positive magnitudes, at most 2^63.
func middleRatio(lo, hi fraction) (fraction, bool) {
	a, b, c, d := lo.p, hi.p, lo.q, hi.q
	cancel := func(x, y *uint64) {
		g := gcd(*x, *y)
		*x /= g
		*y /= g
	}
	cancel(&a, &c)
	cancel(&a, &d)
	cancel(&b, &c)
	cancel(&b, &d)
	h, l := bits.Mul64(a, b)
	u := root128(h, l)
	h, l = bits.Mul64(c, d)
	v := root128(h, l)
	return fraction{u, v}, u != 0 && v != 0
}

// Recover the primitive row vector from ratios to row zero. The
// least common multiple of the denominators is the first primitive
// magnitude, so any larger intermediate than 2^63 is a rejection.
func (v view) level() (leveled, bool) {
	const top = uint64(1) << 63
	ratio := make([]fraction, v.rows)
	lcm := uint64(1)
	for i := range v.rows {
		lo := v.ratio(i, 0)
		hi := lo
		for j := 1; j < v.cols; j++ {
			f := v.ratio(i, j)
			if f.cmp(lo) < 0 {
				lo = f
			}
			if f.cmp(hi) > 0 {
				hi = f
			}
		}
		a, ok := middleRatio(lo, hi)
		if !ok {
			return leveled{}, false
		}
		next := a.q / gcd(lcm, a.q)
		if next > top/lcm {
			return leveled{}, false
		}
		lcm *= next
		ratio[i] = a
	}
	z := leveled{v, make([]uint64, v.rows), make([]uint64, v.cols)}
	for i, a := range ratio {
		t := lcm / a.q
		if a.p > top/t {
			return leveled{}, false
		}
		z.rowscale[i] = a.p * t
	}
	// Each column sees every kernel value. Its remaining gcd is the
	// integer scale when the common profile itself is primitive.
	for i, w := range z.rowscale {
		for j := range v.cols {
			a := v.at(i, j)
			if a%w != 0 {
				return leveled{}, false
			}
			if z.colscale[j] != 1 {
				z.colscale[j] = gcd(z.colscale[j], a/w)
			}
		}
	}
	return z, true
}
