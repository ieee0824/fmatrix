package factorgrid

// The positive integers 1..(3^(r+1)-1)/2, written in balanced
// ternary, give exactly one representative of every nonzero
// {-1,0,1}-profile on intersection sizes 0..r, up to sign.
// Index zero means balanced ternary 1. The units digit is F(0).
func ternaryProfile(index int, dst []int64) {
	n := index + 1
	for i := range dst {
		a := (n+1)%3 - 1
		dst[i] = int64(a)
		n = (n - a) / 3
	}
}

// Invert T_j=sum_t choose(t,j) H_t for one row. At the start of
// pass p, entries j>=p have coefficients choose(t-p,j-p), so the
// first one is itself a requested output: the sum for t>=p.
// Save those r sums before overwriting them.
func ternaryRow(out, a, suffix []int64, paired bool, twin int64) {
	r := len(a) - 1
	for p := 0; p < r; p++ {
		suffix[p] = a[p]
		end := p
		if paired && p == 0 {
			end = 1
		} // H_0 is x of the complement.
		for j := r - 1; j >= end; j-- {
			a[j] -= a[j+1]
		}
	}
	if paired {
		a[0] = twin
	}
	// A positive highest trit at j gives 3^j, 3^j+i and
	// 3^j-i for 1<=i<=(3^j-1)/2. Only the very last block
	// contains suffixes of length at least two. Install those
	// directly without an otherwise redundant addition.
	power := 1
	for j, h := range a {
		center := power - 1
		out[center] = h
		half := power / 2
		for i := 1; i <= half; i++ {
			out[center-i] = h - out[i-1]
		}
		if j < r {
			for i := 1; i <= half; i++ {
				out[center+i] = h + out[i-1]
			}
			power *= 3
			continue
		}

		i := 1
		for l, p := r-1, power/3; l >= 0; l, p = l-1, p/3 {
			stop := (power - p) / 2
			for ; i < stop; i++ {
				out[center+i] = h + out[i-1]
			}
			out[center+i] = suffix[l]
			i++
		}
	}
}

// At k=2r, complementary rows interchange t and r-t. An increment
// of the positive balanced code changes trailing +1s to -1s,
// and increments one more trit. Update the reflected code at the
// same time without a permutation table. It can have either sign.
func reflectTernary(dst, src []int64) {
	high := (2*len(src) + 1) / 3
	reflected := 0
	for i := range dst {
		place := high
		for n := i; n%3 == 1; n /= 3 {
			reflected -= 2 * place
			place /= 3
		}
		reflected += place
		if reflected < 0 {
			dst[i] = -src[-reflected-1]
		} else {
			dst[i] = src[reflected-1]
		}
	}
}
