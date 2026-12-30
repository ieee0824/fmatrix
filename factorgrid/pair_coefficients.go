package factorgrid

// If two coefficients have the same parity, find u,v with u+v=d
// and v-u=e in the int64 ring. Forming BOTH halves independently
// after wraparound can give inconsistent top bits. Either lift of
// (d+e)/2 works, provided that the other coefficient follows from it.
func halves(d, e int64) (u, v int64, ok bool) {
	if (d^e)&1 != 0 {
		return 0, 0, false
	}
	v = (d + e) >> 1
	return d - v, v, true
}

// At representative intersection i the within-side distance is
// q-i and the other-side distance is i+1. After the signs on the
// two endpoints, convert both functions into the binomial basis.
// In that basis D[q-1]+E[q-1] is always zero, because the first q
// samples of the two functions are reversals up to a common sign.
func pairCoefficients(weights []int64, method JohnsonMethod) ([]int64, bool, error) {
	q := len(weights) - 2
	d, e := make([]int64, q+1), make([]int64, q+1)
	for i := range q + 1 {
		d[i], e[i] = weights[q-i], weights[i+1]
		if q&1 != 0 {
			d[i] = -d[i]
		}
	}
	differences(d)
	differences(e)
	out := make([]int64, 2*(q+1))
	repair := false
	for j, a := range d {
		b := e[j]
		var x, y int64
		switch method {
		case ComplementPairs:
			x, y = -a, b
		case PrunedPairs:
			x, y = a, a+b
		case SplitPairs:
			var ok bool
			x, y, ok = halves(a, b)
			if !ok {
				if j != q {
					return nil, false, ErrLayerMethod
				}
				// The top contributes only to its own output pair. Its
				// correction never needs to flow through a lower level.
				repair = true
				x, y = b-a, a
			}
		default:
			return nil, false, ErrLayerMethod
		}
		out[2*j], out[2*j+1] = x, y
	}
	return out, repair, nil
}
