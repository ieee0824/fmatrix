package factorgrid

import "math/bits"

// MergeTierWorstRatio returns the sharp addition ratio of the
// hierarchy of CompileMergeTiers before transposition. The fraction
// need not be reduced. The convention with fewer than two active
// leaves is one. The supremum allows arbitrary numbers of outputs
// and coefficient symbols. Time O(ceil(log_width(active))) with a
// constant number of words, even beyond the physical input limit.
func MergeTierWorstRatio(active, width int) (num, den uint64, err error) {
	if active < 0 || width < 2 {
		return 0, 0, ErrShape
	}
	if active <= width {
		return 1, 1, nil
	}
	d, B := uint64(active), uint64(width)
	if B == 2 {
		return uint64(bits.Len64(d - 1)), 1, nil
	}

	// Only the last group can be short. Its one-sided deficit,
	// clipped to one, is n/r. Even a singleton tail starts at one.
	x, h := (d-1)/B, uint64(2)
	n, r := uint64(1), uint64(1)
	for x >= B {
		b := x%B + 1
		q := (b - 1) / 2
		switch {
		case b <= 2:
			n, r = 1, 1
		case b&1 == 1 || q*n >= r:
			n, r = 1, q
		default:
			n, r = n+r, (q+1)*r
		}
		x /= B
		h++
	}
	b, C := x+1, uint64(1)
	if h > 2 {
		C = (B - 1) / 2
	}
	if b == 2 {
		return (2*h-1)*C - 1, C, nil
	}
	a, e := uint64(0), uint64(1)
	take := func(p, q uint64) {
		u, v := bits.Mul64(p, e)
		w, z := bits.Mul64(a, q)
		if u > w || u == w && v > z {
			a, e = p, q
		}
	}
	k, s := (b-1)/2, b/2
	if k >= 2 {
		take(2*k-3, k)
	}
	if b&1 == 0 {
		take((2*s-3)*C-1, s*C)
	}
	top, loss := (b-2)*C*r, r+C*n
	if top > loss {
		take(top-loss, (s+1)*C*r)
	}
	return (2*h-1)*e + a, e, nil
}
