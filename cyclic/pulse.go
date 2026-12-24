// Package cyclic multiplies integer matrices whose rows and columns
// have two or more levels or are constant in a cyclic order. The order
// may differ across rows and columns. Only the inner dimensions must agree.
package cyclic

import (
	"errors"
	"math"
)

var (
	ErrShape = errors.New("cyclic: invalid dimensions or slice length")
	ErrPulse = errors.New("cyclic: invalid width or unrepresentable signal")
	ErrRange = errors.New("cyclic: cannot certify signed 64-bit products")
)

// Pulse describes k integer values. At position i the value is Inside
// if (Step*i + Offset) mod k < Width, and Outside otherwise. The modulus
// gives a nonnegative residue even for a negative step or offset.
// Width is in [0,k]. The step need not be coprime to k.
type Pulse struct {
	Step, Offset, Width int32
	Inside, Outside     int32
}

func dimension(k int) bool { return k > 0 && k <= math.MaxInt32 }

func residue(x int32, k uint32) uint32 {
	if uint32(x) < k {
		return uint32(x)
	}
	r := x % int32(k)
	if r < 0 {
		r += int32(k)
	}
	return uint32(r)
}

func gcd(a, b uint32) uint32 {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// Returns g=gcd(a,m) and the inverse of a/g modulo m/g. The inverse
// is zero for the trivial one-position cycle.
func reduction(a, m uint32) (uint32, uint32) {
	if a == 1 {
		return 1, 1
	}
	u, v := int64(0), int64(1)
	r, s := m, a
	for s != 0 {
		q := r / s
		r, s = s, r-q*s
		u, v = v, u-int64(q)*v
	}
	if u < 0 {
		u += int64(m / r)
	}
	return r, uint32(u)
}

func productMod(a, b, m uint32) uint32 {
	_, r := divmod(uint64(a)*uint64(b), m)
	return r
}

func negative(x, m uint32) uint32 {
	if x == 0 {
		return 0
	}
	return m - x
}

// Pulse placement after deleting unreachable residues. At normalized
// time i use (step*i+offset) mod period, or on the left, the inverse
// permutation taking residues back to their original time coordinate.
type signal struct {
	period, step, offset, width uint32
	in, out                     int32
	total                       int64
}

func magnitude(x int32) int64 {
	v := int64(x)
	return max(v, -v)
}

func normalize(x Pulse, k uint32, left bool) (signal, int64, error) {
	if uint32(x.Width) > k {
		return signal{}, 0, ErrPulse
	}
	a, b := residue(x.Step, k), residue(x.Offset, k)
	g, inv := reduction(a, k)
	p := k / g
	// In [0,width) count the residues equal to b mod g.
	r := b % g
	w := (uint32(x.Width) + g - 1 - r) / g
	if w == 0 || w == p || x.Inside == x.Outside {
		v := x.Outside
		if w == p {
			v = x.Inside
		}
		return signal{period: 1, in: v, out: v, total: int64(v)}, magnitude(v), nil
	}
	a, b = a/g, b/g
	if left {
		a, b = inv, negative(productMod(inv, b, p), p)
	}
	s := signal{p, a, b, w, x.Inside, x.Outside,
		int64(x.Inside)*int64(w) + int64(x.Outside)*int64(p-w)}
	return s, max(magnitude(x.Inside), magnitude(x.Outside)), nil
}
