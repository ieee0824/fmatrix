package cyclic

// Detect recognizes an exact two-level cyclic interval in a nonempty
// slice. It does not require the period, stride or either level. A
// successful description may use the opposite orientation from the
// generator. Detection uses constant space and O(k log(k+1)) time.
func Detect(values []int32) (Pulse, bool) {
	if !dimension(len(values)) {
		return Pulse{}, false
	}
	return detect(values, len(values), 1)
}

// values is a strided signal, beginning at its first element. Each
// possible index (k-1)*stride is already known to be in bounds.
func detect(values []int32, k, stride int) (Pulse, bool) {
	low, high := values[0], values[0]
	u, first := 0, 0
	for i := 1; i < k; i++ {
		x := values[i*stride]
		if x != low {
			if u == 0 {
				high = x
				first = i
			} else if x != high {
				return Pulse{}, false
			}
			u++
		}
	}
	if u == 0 {
		return Pulse{Inside: low, Outside: low}, true
	}
	// Use the smaller class as the target. For two points inside
	// this interval the cyclic separation is unambiguous up to sign.
	if u > k-u {
		low, high = high, low
		u = k - u
		first = 0
	}
	m := uint32(k)
	var a uint32
	for i := first + 1; i < k; i++ {
		if values[i*stride] != high {
			continue
		}
		h := i - first
		if gcd(uint32(h), m) != 1 {
			continue
		}
		// A whole-signal shift h loses delta target points. If this
		// is a pulse, its step times h must be +/- delta modulo k.
		delta := uint32(0)
		j := h
		for t := range k {
			if values[t*stride] == high && values[j*stride] != high {
				delta++
			}
			j++
			if j == k {
				j = 0
			}
		}
		_, inv := reduction(uint32(h), m)
		a = productMod(delta, inv, m)
		break
	}
	if a == 0 {
		// In a pulse with at least two hits in its fundamental
		// period there is always a unit difference to some other
		// hit. The remaining possibility is a single residue class.
		if k%u != 0 {
			return Pulse{}, false
		}
		a = uint32(u)
	}
	g, s := reduction(a, m)
	if uint32(u)%g != 0 {
		return Pulse{}, false
	}
	// Find a target with a non-target predecessor in cyclic order.
	// The same phase works for every copy of the fundamental period.
	j := k - int(s)
	if j == k {
		return Pulse{}, false
	}
	for i := range k {
		if values[i*stride] == high && values[j*stride] != high {
			b := negative(productMod(a, uint32(i), m), m)
			x := Pulse{int32(a), int32(b), int32(u), high, low}
			for t := range k {
				if (b < uint32(u)) != (values[t*stride] == high) {
					return Pulse{}, false
				}
				b += a
				if b >= m {
					b -= m
				}
			}
			return x, true
		}
		j++
		if j == k {
			j = 0
		}
	}
	return Pulse{}, false
}
