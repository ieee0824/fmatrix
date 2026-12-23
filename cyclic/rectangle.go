package cyclic

// All moduli are in [1,2^31). In the calls below a*n+b fits uint64,
// and the quotient fits a word. Keep short progressions on the narrow
// division path even when the initial product needed two words.
func divmod(x uint64, m uint32) (uint32, uint32) {
	var q uint32
	if x>>32 == 0 {
		q = uint32(x) / m
	} else {
		q = uint32(x / uint64(m))
	}
	return q, uint32(x) - q*m
}

// Below p, count numbers congruent to p mod a and less than t.
// The full t-prefix has q copies per residue and one extra for
// residues below r, where t=q*a+r.
func prefix(p, a, t, q, r uint32) uint32 {
	if p < t {
		return p / a
	}
	if p%a < r {
		return q + 1
	}
	return q
}

// rectangle counts 0 <= i < n with (a*i+b) mod m < t. Arguments are
// reduced, 0 <= n,t <= m. A reflection and one Euclidean descent at
// each stage suffice. The modulus halves at every nonterminal step.
func rectangle(n, m, a, b, t uint32) uint32 {
	var sum uint32
	for n != 0 && t != 0 {
		if t == m {
			return sum + n
		}
		if a == 0 || n == 1 {
			if b < t {
				return sum + n
			}
			return sum
		}
		// r -> t-1-r (mod m) permutes the target and its complement.
		if a > m-a {
			a = m - a
			if b < t {
				b = t - 1 - b
			} else {
				b = m + t - 1 - b
			}
		}
		if a == 1 {
			if b < t {
				sum += min(n, t-b)
			}
			if b+n > m {
				sum += min(t, b+n-m)
			}
			return sum
		}
		h, end := divmod(uint64(a)*uint64(n)+uint64(b), m)
		q := t / a
		r := t - q*a
		// Count [0,h*m), subtract [0,b) and append [h*m,h*m+end).
		// A whole block j has q hits, plus one iff (b-j*m) mod a < r.
		// Temporary subtraction may wrap, but the result is <= n.
		sum += h*q + prefix(end, a, t, q, r) - prefix(b, a, t, q, r)
		if r == 0 || h == 0 {
			break
		}
		step := m % a
		if step != 0 {
			step = a - step
		}
		n, m, a, b, t = h, a, step, b%a, r
	}
	return sum
}
