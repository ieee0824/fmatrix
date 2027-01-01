package digitwork

import (
	"math"
	"testing"
)

// All estimates below concern independent, uniform ternary entries. No
// independence between output cells or between the three rows is needed.
const postOverlapK = 1024

// Let I count simultaneous nonzero entries and X be one true dot product.
// Then I+X=2 N+, where N+ ~ Bin(K,2/9). I-X has the same distribution.
// Return a two-sided union bound on Pr(I+|X| >= t) for every t.
func postOverlapTail(k int) []float64 {
	p := make([]float64, k+1)
	p[0] = 1
	for i := 0; i < k; i++ {
		for j := i + 1; j >= 1; j-- {
			p[j] = (7*p[j] + 2*p[j-1]) / 9
		}
		p[0] *= 7.0 / 9
	}
	out := make([]float64, 2*k+2)
	s := 0.0
	for j := k; j >= 0; j-- {
		s += 2 * p[j]
		out[2*j] = min(1.0, s)
		if j > 0 {
			out[2*j-1] = out[2*j]
		}
	}
	return out
}

// Replace each support vector by its XOR fold into f bits. D is the
// Hamming distance of the folds. U=(W_A+W_B-D)/2 >= I. Each bucket gives
// U+X=floor(sum (A+B)^2/2) because its mismatch count has parity D_j.
// The summand is 0,1,4 with probabilities 3/9,4/9,2/9. The formula for
// U-X is identical. Equal-size buckets up to rounding are disjoint.
func postOverlapFoldTail(k, f int) []float64 {
	blocks := make(map[int][]float64)
	law := []float64{1}
	for j := 0; j < f; j++ {
		n := k / f
		if j < k%f {
			n++
		}
		block, ok := blocks[n]
		if !ok {
			p := []float64{1}
			for i := 0; i < n; i++ {
				q := make([]float64, len(p)+4)
				for s, v := range p {
					q[s] += v / 3
					q[s+1] += 4 * v / 9
					q[s+4] += 2 * v / 9
				}
				p = q
			}
			block = make([]float64, 2*n+1)
			for s, v := range p {
				block[s/2] += v
			}
			blocks[n] = block
		}
		q := make([]float64, len(law)+len(block)-1)
		for s, v := range law {
			for d, p := range block {
				q[s+d] += v * p
			}
		}
		law = q
	}
	out := make([]float64, len(law)+1)
	s := 0.0
	for j := len(law) - 1; j >= 0; j-- {
		s += 2 * law[j]
		out[j] = min(1.0, s)
	}
	return out
}

// Packed Z=x+b(y+c h). A parity-known low digit uses a representative
// modulo 2b, otherwise modulo b. In either case x-r=factor*b*a and
// y-s=c*d-factor*a. We require |a|,|d|<=m-1. The two offline thresholds
// below use |r|<=|x| and |s|<=|y|+factor*(m-1). The ONLINE comparisons
// use U_x+|r|<factor*b*m, U_y+|s|+factor*(m-1)<c*m.
// If U_x+b U_y+bc U_h+|measured Z|+K-1 <= 2^25, all partial sums were
// exact. The offline test allows one more K-1 for the coarse error bound.
type postOverlapModel struct{ b, c, m, factor int }

func (p postOverlapModel) limits() [3]int {
	x := p.factor*p.b*p.m - 1
	y := p.c*p.m - 2*p.factor*(p.m-1) - 1
	h := ((1 << 25) - 2*(postOverlapK-1) - x - p.b*y) / (p.b * p.c)
	return [3]int{x, y, h}
}

func (p postOverlapModel) expected(tail []float64, rows, n int) float64 {
	v := p.limits()
	return float64(rows*n) * (tail[v[0]+1] + tail[v[1]+1] + tail[v[2]+1])
}

// With the true parity of each of x and y (via XOR support tables), use
// representatives modulo 2b and 2c. Then x-r=2b*a, y-s=2c*d-2a,
// h-t=-2d. The centered representative is taken in [-b,b) or [-c,c).
// The fact that the incoming carry 2a is even is essential here.
func TestPostOverlapDoubleParity(t *testing.T) {
	const k, b, c, u = postOverlapK, 205, 203, 20
	const p = b*u + 1
	g, h := p, c
	for h != 0 {
		g, h = h, g%h
	}
	if p <= 4095 || g != 1 {
		t.Fatal(p, g)
	}
	center := func(x, b int) int {
		x %= 2 * b
		if x < -b {
			x += 2 * b
		}
		if x >= b {
			x -= 2 * b
		}
		return x
	}
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}
	for x := -k; x <= k; x++ {
		r := center(x, b)
		a := (x - r) / (2 * b)
		if (x-r)%2 != 0 || (x-r)%b != 0 || abs(r) > abs(x) {
			t.Fatal(x, r)
		}
		if abs(x)+abs(r) < 4*b && abs(a) > 1 {
			t.Fatal(x, r, a)
		}
		for incoming := -1; incoming <= 1; incoming++ {
			s := center(x+2*incoming, c)
			d := (x + 2*incoming - s) / (2 * c)
			if (x-s)%2 != 0 || (x+2*incoming-s)%c != 0 {
				t.Fatal(x, s, d)
			}
			if abs(x)+abs(s)+2 < 4*c && abs(d) > 1 {
				t.Fatal(x, s, d)
			}
			if x-s-2*u*b*incoming != 2*(c*d-p*incoming) {
				t.Fatal("carry identity")
			}
		}
	}
	// W+X for one ternary inner product: increments 0,1,2 with
	// probabilities 5/9,2/9,2/9. Only row weights are used here.
	prob := make([]float64, 2*k+1)
	prob[0] = 1
	for i := 0; i < k; i++ {
		for j := 2*i + 2; j >= 0; j-- {
			num := 5 * prob[j]
			if j >= 1 {
				num += 2 * prob[j-1]
			}
			if j >= 2 {
				num += 2 * prob[j-2]
			}
			prob[j] = num / 9
		}
	}
	const xMax = 4*b - 1
	const yMax = 4*c - 5
	const hMax = ((1 << 25) - 2*(k-1) - xMax - b*yMax) / (b * c)
	tail := func(s int) float64 {
		total := 0.0
		for _, v := range prob[s:] {
			total += 2 * v
		}
		return total
	}
	const rows, n = 512, 1536
	exceptions := rows * n * (tail(xMax+1) + tail(yMax+1) + tail(hMax+1))
	if xMax != 819 || yMax != 807 || hMax != 802 || math.Abs(exceptions-6.93717332044) > 1e-7 {
		t.Fatal(xMax, yMax, hMax, exceptions)
	}
	// The provisional sum may cross 2^24. Use integer shifts and
	// additions, and convert the measured single to int before subtraction.
	const provisional = (b*u + c) * 4095
	if provisional <= 1<<24 || provisional >= 1<<30 {
		t.Fatal(provisional)
	}
	const xorWords = (2 * rows / 64) * (k / 8) * (247 + n)
	const checkWords = (rows / 12) * n * (2 * k / 64)
	t.Logf("double parity: expected primary retries <= %.10g, auxiliary rows %d, XOR words %d, AND-popcount words %d", exceptions, (rows+11)/12, xorWords, checkWords)
}

// Auxiliary row U=sum_{i=0}^11 2^i(Y_i-20X_i) at a fixed inner position.
// Q=min(3,floor(|U|/2^14)) fits two bitplanes. Subtract the certified
// lower bound 2^14*Q at zero entries of B from the precomputed l1 norm.
// This bounds the sum of absolute products without intersecting the
// support masks for every original row. A short last packet of eight
// triples satisfies 21*(2^8-1)*1024 < 2^24 before the product.
func TestPostOverlapAuxiliaryPlanes(t *testing.T) {
	const k, u, step = postOverlapK, 20, 1 << 14
	const capU = (u + 1) * 4095
	// Distribution indexed by U plus its maximum possible absolute value.
	p := []float64{1}
	for i := 0; i < 12; i++ {
		scale := 1 << i
		q := make([]float64, len(p)+2*(1+u)*scale)
		for j, v := range p {
			if v == 0 {
				continue
			}
			for a := 0; a < 3; a++ {
				for b := 0; b < 3; b++ {
					q[j+(u*a+b)*scale] += v / 9
				}
			}
		}
		p = q
	}
	mass, mu, second := 0.0, 0.0, 0.0
	for j, v := range p {
		w := j - capU
		if w < 0 {
			w = -w
		}
		q := min(3, w/step)
		rest := w - q*step
		if rest < 0 || q < 0 || q > 3 {
			t.Fatal(w, q)
		}
		// W' +/- V has one independent increment per k. Conditional
		// on U the increment is rest, zero, or 2*w with equal probability.
		mass += v
		x, y := float64(rest), float64(2*w)
		mu += v * (x + y) / 3
		second += v * (x*x + y*y) / 3
	}
	variance := second - mu*mu
	gap := float64((1<<25)-2*(k-1)) - k*mu
	// Bernstein with maximum centered increment bounded by 2*capU;
	// union over both signs. No independence across columns is used.
	bound := 2 * math.Exp(-gap*gap/(2*(k*variance+2*capU*gap/3)))
	if math.Abs(mass-1) > 1e-11 || math.Abs(k*mu-25581746.8964) > 0.001 || gap <= 0 || bound >= 1.119e-7 {
		t.Fatal(mass, k*mu, variance, gap, bound)
	}
	if 21*255*k >= 1<<24 {
		t.Fatal("last partial packet")
	}
	t.Logf("auxiliary W': mean %.7g, upper bound per column %.10g, expected retries for 42 complete rows <= %.10g", k*mu, bound, 42*1536*bound)
}

func TestPostOverlapBounds(t *testing.T) {
	const k, rows, n = postOverlapK, 512, 1536
	seven := postOverlapModel{223, 223, 3, 1}
	two := postOverlapModel{255, 255, 2, 1}
	twelve := postOverlapModel{187, 299, 2, 2}
	full := postOverlapTail(k)
	for _, v := range []struct {
		p         postOverlapModel
		want      [3]int
		perMatrix float64
	}{
		{seven, [3]int{668, 664, 671}, 5.62421808679e-8},
		{two, [3]int{509, 507, 513}, 102063.118482},
		{twelve, [3]int{747, 593, 598}, 0.52105633727},
	} {
		got := v.p.expected(full, rows, n)
		if v.p.limits() != v.want || math.Abs(got-v.perMatrix) > 1e-8*v.perMatrix {
			t.Fatal(v.p, v.p.limits(), got, v.want, v.perMatrix)
		}
		t.Logf("model=%v limits=%v expected exceptions <= %.12g", v.p, v.p.limits(), got)
	}
	for _, v := range []struct {
		bits     int
		expected float64
	}{
		{256, 103164.4420383}, {320, 19235.5220918}, {384, 2728.76615665},
		{448, 296.932466898}, {512, 24.495382083}, {1024, 5.62421808679e-8},
	} {
		tail := postOverlapFoldTail(k, v.bits)
		got := seven.expected(tail, rows, n)
		if math.Abs(got-v.expected) > 1e-8*v.expected {
			t.Fatal(v, got)
		}
		if v.bits == k {
			for j, w := range full {
				if math.Abs(w-tail[j]) > 1e-12 {
					t.Fatal("exact support", j, w, tail[j])
				}
			}
		}
		// First count f/64 XOR-popcount words per original row and
		// column, then at most three full AND-popcounts per flagged group.
		wordBound := float64(3*rows*n*(v.bits/64)) + 3*(k/64)*got
		t.Logf("fold %d bits: full retries <= %.8g; word pairs <= %.8g", v.bits, got, wordBound)
	}
	t.Logf("8 groups: one b=255 group per 8, full-support exceptions <= %.9g",
		two.expected(full, rows/8, n)+seven.expected(full, 7*rows/8, n))
}

// Check the local uniqueness argument for full supports. The carry
// witnesses also test the simultaneous middle digit with incoming carry.
func TestPostOverlapCarryConditions(t *testing.T) {
	center := func(x, d int) int {
		t := x % d
		if t < -d/2 {
			t += d
		}
		if t > (d-1)/2 {
			t -= d
		}
		return t
	}
	abs := func(x int) int {
		if x < 0 {
			return -x
		}
		return x
	}
	for _, p := range []postOverlapModel{{223, 223, 3, 1}, {255, 255, 2, 1}, {187, 299, 2, 2}} {
		d := p.b * p.factor
		for x := -postOverlapK; x <= postOverlapK; x++ {
			r := center(x, d)
			a := (x - r) / d
			if abs(x)+abs(r) < d*p.m && abs(a) >= p.m {
				t.Fatal(p, x, r, a)
			}
			if abs(r) > abs(x) {
				t.Fatal("representative", p, x, r)
			}
			if p.factor == 2 && ((x-r)%p.b != 0 || (x-r)%2 != 0) {
				t.Fatal(p, x, r)
			}
		}
		for a := 1 - p.m; a < p.m; a++ {
			for y := -postOverlapK; y <= postOverlapK; y++ {
				s := center(y+p.factor*a, p.c)
				d := (y + p.factor*a - s) / p.c
				if abs(y)+abs(s)+p.factor*(p.m-1) < p.c*p.m && abs(d) >= p.m {
					t.Fatal(p, a, y, s, d)
				}
			}
		}
	}
}

func TestPostOverlapExtraRows(t *testing.T) {
	// m=3,g=7,b=223,u=10. No post-test needed for the auxiliary row.
	const l7 = (10 + 1) * (2187 - 1) / 2
	if l7 != 12023 || l7*postOverlapK > 1<<24 || 223*10+1 < 2187 {
		t.Fatal(l7)
	}
	// In 8 groups the extra triple has b=255,m=2. Its check (x-2h)
	// contributes 255a+2c. Reduction modulo 4 detects any nonzero pair.
	for a := -1; a <= 1; a++ {
		for c := -1; c <= 1; c++ {
			if ((255*a+2*c)%4 == 0) != (a == 0 && c == 0) {
				t.Fatal(a, c)
			}
		}
	}
	// With parity-known low digit and b=187,c=299, D=299C-4116A.
	// |A|,|C|<=4095; 4116 exceeds this bound and gcd(4116,299)=1.
	const b, c, u = 187, 299, 11
	const p = 2 * (u*b + 1)
	a0, c0 := p, c
	for c0 != 0 {
		a0, c0 = c0, a0%c0
	}
	if p < 4096 || a0 != 1 {
		t.Fatal(p, a0)
	}
	const l12 = (u + 1) * 4095
	const provisional = (b*u + c/2) * 4095
	// The leading nonzero trit dominates all lower bits, and the lower
	// signed terms have mean zero. E|sum_i 2^i X_i|<=0.8*2^11.
	// The auxiliary input l1 norm is a sum of K independent [0,l12]
	// variables. Hoeffding bounds the chance that the measured value
	// cannot be certified just from equality to the provisional value.
	mu := float64(postOverlapK*(u+1)) * 0.8 * 2048
	threshold := float64((1 << 25) - (postOverlapK - 1) - provisional)
	prob := math.Exp(-2 * (threshold - mu) * (threshold - mu) / float64(postOverlapK*l12*l12))
	if threshold <= mu || prob >= 1.734e-7 || provisional >= 1<<24 {
		t.Fatal(mu, threshold, prob)
	}
	t.Logf("12 groups: E[l1] <= %.3f; preliminary range rejection <= %.9g", mu, prob)
}
