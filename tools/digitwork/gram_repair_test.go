package digitwork

import (
	"math/big"
	"math/rand"
	"testing"
)

// gramRepairParity computes the low bit of every dot product in blocks of
// 64 output rows. Stack the two low-digit matrices to share the B masks.
func gramRepairParity(a, b []int8, m, k, n int) ([]uint64, int) {
	groups, chunks := (m+63)/64, (k+7)/8
	left := make([]uint64, groups*k)
	right := make([]uint8, chunks*n)
	for i := 0; i < m; i++ {
		for l := 0; l < k; l++ {
			if a[i*k+l] != 0 {
				left[(i/64)*k+l] |= uint64(1) << (i % 64)
			}
		}
	}
	for l := 0; l < k; l++ {
		for j := 0; j < n; j++ {
			if b[l*n+j] != 0 {
				right[(l/8)*n+j] |= uint8(1) << (l % 8)
			}
		}
	}
	out := make([]uint64, groups*n)
	var table [256]uint64
	xors := 0
	for g := 0; g < groups; g++ {
		for first := 0; first < k; first += 8 {
			r := min(8, k-first)
			for l := 0; l < r; l++ {
				v, p := left[g*k+first+l], 1<<l
				table[p] = v
				for h := 1; h < p; h++ {
					table[p+h] = v ^ table[h]
					xors++
				}
			}
			for j := 0; j < n; j++ {
				out[g*n+j] ^= table[right[(first/8)*n+j]]
				xors++
			}
		}
	}
	return out, xors
}

// Tiny independent oracle for the Gram energy, not a fast Gram kernel.
// The diagonal contributes once; off-diagonal symmetric pairs twice.
func gramRepairEnergy(a, b []int8, m, k, n int) int64 {
	var e int64
	for p := 0; p < k; p++ {
		for q := p; q < k; q++ {
			var u, v int64
			for i := 0; i < m; i++ {
				u += int64(a[i*k+p]) * int64(a[i*k+q])
			}
			for j := 0; j < n; j++ {
				v += int64(b[p*n+j]) * int64(b[q*n+j])
			}
			e += u * v
			if p != q {
				e += u * v
			}
		}
	}
	return e
}

type gramRepairCounts struct {
	odd, ties, extra, fixed int
}

func gramRepairAbs(v int64) int64 {
	if v < 0 {
		return -v
	}
	return v
}

// z is the exact packed integer. On return it holds the exact quotient
// after removal of this digit. Only pass a verified energy and parity.
// The test sizes fit int64 for every term and sum.
func gramRepairDigit(z []int64, m, n, offset int, base, energy int64, parity []uint64, dot func(i, j int) int64) ([]int64, gramRepairCounts) {
	if base < 3 || base%2 == 0 || len(z) != m*n {
		panic("shape or radix")
	}
	var stats gramRepairCounts
	x := make([]int64, len(z))
	diff := energy
	for p, v := range z {
		i, j := offset+p/n, p%n
		r := v % base
		if r > base/2 {
			r -= base
		} else if r < -base/2 {
			r += base
		}
		par := int64((parity[(i/64)*n+j] >> (i % 64)) & 1)
		if r&1 != par {
			stats.odd++
			switch {
			case r < 0:
				r += base
			case r > 0:
				r -= base
			default:
				// Two equal-norm representatives: always ask the oracle.
				stats.ties++
				r = dot(p/n, j)
			}
		}
		x[p] = r
		diff -= r * r
	}
	if diff < 0 || diff%(4*base) != 0 {
		panic("incompatible norm or parity")
	}
	if diff > 0 {
		buckets := make([][]int, base)
		for p, v := range x {
			level := gramRepairAbs(v)
			if level < base && 4*base*(base-level) <= diff {
				buckets[level] = append(buckets[level], p)
			}
		}
		for level := base - 1; level >= 0 && diff != 0; level-- {
			for _, p := range buckets[level] {
				if diff == 0 {
					break
				}
				v := dot(p/n, p%n)
				stats.extra++
				if v != x[p] {
					stats.fixed++
					diff -= v*v - x[p]*x[p]
					x[p] = v
				}
			}
		}
	}
	if diff != 0 {
		panic("inconsistent Gram certificate")
	}
	for p := range z {
		if (z[p]-x[p])%base != 0 {
			panic("inconsistent packed word")
		}
		z[p] = (z[p] - x[p]) / base
	}
	return x, stats
}

func TestGramRepairRepresentatives(t *testing.T) {
	for _, b := range []int64{3, 5, 7, 89, 127, 147} {
		for want := -6 * b; want <= 6*b; want++ {
			z := []int64{want - 123*b}
			out, c := gramRepairDigit(z, 1, 1, 0, b, want*want, []uint64{uint64(want & 1)}, func(i, j int) int64 { return want })
			if out[0] != want || z[0] != -123 {
				t.Fatalf("b=%d want=%d got=%d quotient=%d", b, want, out[0], z[0])
			}
			if (c.ties+c.extra == 1) != (gramRepairAbs(want) >= b) {
				t.Fatalf("unexpected dot count b=%d want=%d counts=%+v", b, want, c)
			}
		}
	}
	// 6 is correct but is visited before the true correction 10 -> -4.
	// Include both signs of the equal-norm representative and a zero.
	want := []int64{6, 10, -7, 7, 0}
	z := append([]int64(nil), want...)
	got, c := gramRepairDigit(z, 1, len(z), 0, 7, 234, []uint64{0, 0, 1, 1, 0}, func(i, j int) int64 { return want[j] })
	if c.ties != 2 || c.extra != 2 || c.fixed != 1 {
		t.Fatalf("unexpected bucket scan %+v", c)
	}
	for i := range want {
		if want[i] != got[i] || z[i] != 0 {
			t.Fatalf("scan at %d", i)
		}
	}
}

func TestGramRepairThreeDigits(t *testing.T) {
	rng := rand.New(rand.NewSource(917))
	for _, shape := range [][4]int{{1, 1, 3, 3}, {9, 19, 7, 3}, {33, 24, 8, 5}, {65, 39, 19, 7}, {70, 127, 11, 11}} {
		m, k, n, base := shape[0], shape[1], shape[2], int64(shape[3])
		a, b := make([]int8, 3*m*k), make([]int8, k*n)
		for i := range a {
			a[i] = int8(rng.Intn(3) - 1)
		}
		for i := range b {
			b[i] = int8(rng.Intn(3) - 1)
		}
		for l := 0; l < k; l++ {
			a[l], a[m*k+l], b[l*n] = -1, 1, 1
		}
		want, z := make([]int64, 3*m*n), make([]int64, m*n)
		for i := 0; i < 3*m; i++ {
			for j := 0; j < n; j++ {
				for l := 0; l < k; l++ {
					want[i*n+j] += int64(a[i*k+l]) * int64(b[l*n+j])
				}
			}
		}
		for p := range z {
			z[p] = want[p] + base*(want[m*n+p]+base*want[2*m*n+p])
		}
		parity, xors := gramRepairParity(a[:2*m*k], b, 2*m, k, n)
		wantXor := 0
		for l := 0; l < k; l += 8 {
			r := min(8, k-l)
			wantXor += ((2*m + 63) / 64) * ((1 << r) - 1 - r + n)
		}
		if xors != wantXor {
			t.Fatal("XOR count")
		}
		for digit := 0; digit < 2; digit++ {
			start := digit * m
			e := gramRepairEnergy(a[start*k:(start+m)*k], b, m, k, n)
			got, _ := gramRepairDigit(z, m, n, start, base, e, parity, func(i, j int) int64 {
				return want[(i+start)*n+j]
			})
			for p, v := range got {
				if v != want[start*n+p] {
					t.Fatalf("shape=%v digit=%d cell=%d", shape, digit, p)
				}
			}
		}
		for p, v := range z {
			if v != want[2*m*n+p] {
				t.Fatalf("bad high digit shape=%v cell=%d", shape, p)
			}
		}
	}
}

// Both tails from coefficients of f(t)^k. The logarithmic derivative
// identity f g' = k f' g gives an exact O(k)-step recurrence for g=f^k.
func gramRepairTail(weights []int64, k, threshold int) *big.Rat {
	degree := len(weights) - 1
	limit := degree*k/2 - threshold
	if limit < 0 {
		return new(big.Rat)
	}
	c := make([]big.Int, limit+1)
	c[0].Exp(big.NewInt(weights[0]), big.NewInt(int64(k)), nil)
	sum := new(big.Int).Set(&c[0])
	var term, scale, rem big.Int
	for i := 1; i <= limit; i++ {
		for j := 1; j <= min(i, degree); j++ {
			scale.SetInt64(int64((k+1)*j-i) * weights[j])
			term.Mul(&c[i-j], &scale)
			c[i].Add(&c[i], &term)
		}
		scale.SetInt64(weights[0] * int64(i))
		c[i].QuoRem(&c[i], &scale, &rem)
		if rem.Sign() != 0 {
			panic("nonintegral coefficient")
		}
		sum.Add(sum, &c[i])
	}
	var norm int64
	for _, w := range weights {
		norm += w
	}
	den := new(big.Int).Exp(big.NewInt(norm), big.NewInt(int64(k)), nil)
	return new(big.Rat).SetFrac(sum.Lsh(sum, 1), den)
}

func TestGramRepairBound(t *testing.T) {
	for _, tc := range []struct {
		k, b     int
		min, max string
	}{
		{768, 147, "0.00000000036633499", "0.00000000036633501"},
		{1024, 127, "0.0010272409", "0.0010272411"},
		{1280, 113, "8.01114", "8.01115"},
	} {
		k, b := tc.k, tc.b
		n, r := int64(k), int64((k+2)/3)
		p := n * r
		weights := []int64{2, 5, 2}
		same := []int64{2, 4, 15, 4, 2}
		mul := func(x *big.Rat, y int64) *big.Rat { return new(big.Rat).Mul(x, big.NewRat(y, 1)) }
		total := mul(gramRepairTail(weights, k, b), p)
		total.Add(total, mul(gramRepairTail(weights, 2*k, 2*b), p*(r-1)*(n-1)))
		total.Add(total, mul(gramRepairTail(same, k, 2*b), p*(r+n-2)))
		lo, _ := new(big.Rat).SetString(tc.min)
		hi, _ := new(big.Rat).SetString(tc.max)
		if total.Cmp(lo) <= 0 || total.Cmp(hi) >= 0 {
			t.Fatalf("k=%d got %s", k, total.FloatString(20))
		}
		t.Logf("K=%d b=%d expected extra dots at most %s (rounded)", k, b, total.FloatString(18))
	}
}
