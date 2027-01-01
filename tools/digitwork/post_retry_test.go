package digitwork

import (
	"math"
	"testing"
)

// The packed SGEMM result is assumed exact here. These probabilities concern
// carries alone, before conditioning on the outcome of any SGEMM certificate.
const (
	postRetryK = 1024
	postRetryG = 512 // triples of rows
	postRetryN = 1536
)

type postRetryStats struct {
	p, joint, middle              float64
	one, more                     [postRetryG + 1]float64
	supportExceptions, maskProbes float64
}

// Given a B column of weight w, different A rows give independent copies of
// S_w, a sum of w uniform ternary variables. By symmetry the same conditioning
// applies to two columns sharing an A row.
func postRetryMoments(b int) postRetryStats {
	const k, g, n, off = postRetryK, postRetryG, postRetryN, postRetryK + 1
	t := (b - 1) / 2
	var weight [k + 1]float64
	weight[0] = 1
	for i := 1; i <= k; i++ {
		for j := i; j > 0; j-- {
			weight[j] = (weight[j] + 2*weight[j-1]) / 3
		}
		weight[0] /= 3
	}
	pmf := make([]float64, 2*k+3)
	next := make([]float64, 2*k+3)
	pmf[off] = 1
	var tail [2*k + 3]float64
	var r postRetryStats
	for w, mass := range weight {
		if w > 0 {
			for j := off - w; j <= off+w; j++ {
				next[j] = (pmf[j-1] + pmf[j] + pmf[j+1]) / 3
			}
			pmf, next = next, pmf
		}
		if mass == 0 {
			continue
		}
		for j := w; j >= 0; j-- {
			tail[j] = tail[j+1] + pmf[off+j]
		}
		// a = round(X/b), c = round((Y+a)/b). One of a,c is
		// nonzero iff |X|>t or |Y|>t. The two raw dots share w.
		q := 2 * tail[t+1]
		large := 2 * tail[b+t+1] // |a| >= 2
		middle := (1 - q) * q
		for a := 1; a <= (k+t)/b; a++ {
			pa := 2 * (tail[a*b-t] - tail[a*b+t+1])
			middle += pa * (tail[t+1-a] + tail[t+1+a])
		}
		r.p += mass * q
		r.joint += mass * q * q
		r.middle += mass * middle

		// A single repair means exactly one digit equal to +1 or -1.
		// More work is needed for |a|>=2, a=0 and |c|>=2, or
		// |a|=1 and c!=0. In the last case Y has a shifted threshold.
		any := q * (2 - q)
		more := large*(2-q) + (q-large)*(tail[t]+tail[t+2])
		zero, one, many := 1.0, 0.0, 0.0
		for j := 1; j <= g; j++ {
			many += one*any + zero*more
			one = one*(1-any) + zero*(any-more)
			zero *= 1 - any
			r.one[j] += mass * one
			r.more[j] += mass * many
		}

		// For five-way checks bound |a|,|c| by 4 from the A row
		// weights. Count exceptional rows regardless of output column.
		if w+t >= 5*b {
			r.supportExceptions += mass * g
		}
		if w+t+4 >= 5*b {
			r.supportExceptions += mass * g
		}
		// For a bound of 3, probe row/column intersections if
		// w+|r|>=4b or w+|s|+3>=4b. After dealing with a first,
		// |s| <= |center(Y)|+3 by distance to the nearest multiple.
		for j := 0; j <= w; j++ {
			v := j - b*((j+t)/b)
			if v < 0 {
				v = -v
			}
			prob := mass * pmf[off+j]
			if j != 0 {
				prob *= 2
			}
			if w+v >= 4*b {
				r.maskProbes += prob * g * n
			}
			if w+v+6 >= 4*b {
				r.maskProbes += prob * g * n
			}
		}
	}
	return r
}

// Conditional bounds for a raw outlier event E_i, given that all earlier
// events failed. Only events sharing a row or column are neighbors. Let k_i
// be the number of earlier neighbors and H=(1-x)^(-d), with pH<=x.
//
// For any conditioning subset, expose the nonneighbors first. They are
// jointly independent of E_i. By induction on the subset size the remaining
// k_i avoidances have conditional probability at least (1-x)^k_i. Thus
// P(E_i | earlier avoided) <= p(1-x)^(-k_i) <= x.
//
// For the other direction subtract intersections E_i E_j for the k_i
// neighbors from p, still conditioning only on the nonneighbors of i.
// At most d of those are neighbors of j. Dropping their avoidances from
// the numerator costs at most H in the denominator by the same induction.
// The remaining events are jointly independent of the pair. Consequently
// P(E_i | earlier avoided) >= p-k_i*joint*H.
//
// Sum k_i = md/2. Concavity of log(1-p*exp(u)) bounds the log of the
// no-event probability below by the chord at k_i=0,d. Concavity of log
// bounds it above by evaluating log(1-p+k_i*joint*H) at the average.
func postRetryBounds(t *testing.T, r postRetryStats) (lo, hi, afterOne float64) {
	t.Helper()
	const m, d = 2 * postRetryG * postRetryN, 2*postRetryG + postRetryN - 2
	x := 1.013 * r.p
	h := math.Exp(-d * math.Log1p(-x))
	if r.p*h > x {
		t.Fatalf("inductive bound failed, pH=%g x=%g", r.p*h, x)
	}
	noLo := math.Exp((m / 2) * (math.Log1p(-r.p) + math.Log1p(-r.p*h)))
	noHi := math.Exp(m * math.Log1p(-r.p+(d/2)*r.joint*h))
	// A repair anywhere in just one triple can succeed only if every
	// other triple is clean. Given those avoidances, this triple is
	// clean with probability at least (1-x)^2. Use the odds ratio.
	afterOne = 1 - noHi*(1+(m/2)*x*(2-x)/((1-x)*(1-x)))
	return 1 - noHi, 1 - noLo, afterOne
}

func TestPostRetry(t *testing.T) {
	const g, n = postRetryG, postRetryN
	for _, tc := range []struct {
		b                   int
		want, lo, hi, more5 float64
	}{
		{195, 7.5536801721, 0.99944909, 0.99950005, 0.00017290228146},
		{199, 4.8031721498, 0.99162964, 0.99195142, 0.00007024297096},
		{201, 3.8178841732, 0.97774450, 0.97828895, 0.00004449056528},
		{203, 3.0282351266, 0.95120973, 0.95196430, 0.00002806130746},
		{205, 2.3967789219, 0.90853081, 0.90942003, 0.00001762471208},
	} {
		r := postRetryMoments(tc.b)
		lo, hi, afterOne := postRetryBounds(t, r)
		want := (r.p + r.middle) * g * n
		t.Logf("b=%d p=%.12g joint=%.12g expected digits=%.10f retry=[%.10f,%.10f] retry after one global repair>=%.10f", tc.b, r.p, r.joint, want, lo, hi, afterOne)
		t.Logf("b=%d expected affected triples=%.10f", tc.b, (2*r.p-r.joint)*g*n)
		if math.Abs(want-tc.want) > 1e-8 || lo < tc.lo || hi > tc.hi || lo > hi {
			t.Errorf("b=%d unexpected moments or retry bounds", tc.b)
		}
		for _, size := range []int{1, 5, 57, g} {
			// The expected count of blocks needing more than one signed
			// unit correction bounds the probability that any need more.
			one := n * (float64(g/size)*r.one[size] + r.one[g%size])
			more := n * (float64(g/size)*r.more[size] + r.more[g%size])
			t.Logf("b=%d triples per block=%d expected single=%.10g expected other nonempty=%.10g", tc.b, size, one, more)
			if size == 5 && math.Abs(more-tc.more5) > 1e-12 {
				t.Errorf("b=%d unexpected five-triple fallback count %.12g", tc.b, more)
			}
		}
		t.Logf("b=%d expected exceptional rows=%.8g expected support probes<=%.8f", tc.b, r.supportExceptions, r.maskProbes)
		if tc.b == 195 {
			// Coarse outward rounding suffices for a short 99.94% proof.
			// p and joint use only positive averages, sums and products.
			// The longest path has < 20000 roundings (relative error
			// < 3e-12). Subnormal contributions are negligible here.
			const d, m, x = 2*g + n - 2, 2 * g * n, 4.865e-6
			const h = 1 / (1 - d*x) // Bernoulli inequality
			if r.p < 4.80250e-6+1e-15 || r.p > 4.80251e-6-1e-15 || r.joint > 2.4428e-11-1e-20 ||
				4.80251e-6*h >= x || m*(4.80250e-6-(d/2)*2.4428e-11*h) <= 7.5 {
				t.Fatal("coarse outward bounds no longer prove exponent > 7.5")
			}
			sum, term := 1.0, 1.0
			for i := 1; i <= 12; i++ {
				term *= 7.5 / float64(i)
				sum += term
			}
			if 1/sum >= 0.0006 || afterOne <= 0.995 || r.supportExceptions > 1.68e-39 || r.maskProbes > 650 {
				t.Fatal("retry or support guarantee failed")
			}
		}
	}
}

// Two check layouts for b=195. The first uses one U for five triples.
// The second uses two length-five chains of 7U_j-U_{j-1}, plus seven
// triples represented by balanced base-7 digits of 4^i on each chain.
func TestPostRetrySingleRepair(t *testing.T) {
	const b = 195
	for _, tc := range []struct {
		radix, norm, blocks int
		coeff               [5][3]int
	}{
		{5, 12697, 103, [5][3]int{{0, 16, -5}, {401, 70, 5}, {-2003, 40, 0}, {-10016, 5, -25}, {-6, 80, -25}}},
		{4, 1937, 9, [5][3]int{{-5, 1, 0}, {-21, 1, -1}, {-1344, 64, 0}, {-84, 4, 12}, {-336, 16, 48}}},
	} {
		m := tc.radix
		var u [10]int
		norm := 0
		for i, v := range tc.coeff {
			u[2*i], u[2*i+1] = b*v[0]-v[1], b*v[1]-v[2]
			for _, a := range v {
				if a < 0 {
					a = -a
				}
				norm += a
			}
		}
		// At the smallest valuation with a nonzero carry, division by
		// m^valuation leaves one unit times a nonzero digit modulo m.
		// This also works for m=4 because every unit here is odd.
		degrees := 0
		for _, w := range u {
			if w == 0 {
				t.Fatal("zero coefficient")
			}
			degree := 0
			for w%m == 0 {
				w /= m
				degree++
			}
			if (m == 4 && w%2 == 0) || degrees&(1<<degree) != 0 {
				t.Fatalf("m=%d invalid valuation %d or unit %d", m, degree, w)
			}
			degrees |= 1 << degree
		}
		if norm != tc.norm || degrees != (1<<10)-1 {
			t.Fatal("inner check bound")
		}

		// Record the syndrome of one positive unit in each coordinate.
		cols := make([][10]int, 0, 114)
		rows, limit := 1, norm
		if m == 5 {
			for _, w := range u {
				cols = append(cols, [10]int{w})
			}
		} else {
			rows, limit = 10, 8*norm+7*3
			for j := 0; j < 10; j++ {
				for _, w := range u {
					var key [10]int
					key[j] = 7 * w
					if j%5 != 4 {
						key[j+1] = -w
					}
					cols = append(cols, key)
				}
			}
			// Weighting chain j by 7^j eliminates all inner terms
			// modulo 7^5. The remaining c sum fits strictly inside
			// that modulus, then so does the a sum.
			if 4*4*4*4*4*4*4 >= 7*7*7*7*7 {
				t.Fatal("outer check bound")
			}
			for i := 0; i < 7; i++ {
				var a, c [10]int
				x := 1 << (2 * i)
				for j := 0; j < 5; j++ {
					d := (x+3)%7 - 3
					x = (x - d) / 7
					c[j], c[5+j], a[5+j] = -d, b*d, -d
				}
				if x != 0 {
					t.Fatal("balanced digit expansion truncated")
				}
				cols = append(cols, a, c)
			}
		}
		if limit*(postRetryK+5) > 1<<24 || (2*postRetryG+len(cols)-1)/len(cols) != tc.blocks {
			t.Fatal("check layout exceeds precision or row budget")
		}
		table := make(map[[10]int]int)
		for i, key := range cols {
			for sign := -1; sign <= 1; sign += 2 {
				var measured [10]int
				for j, w := range key {
					measured[j] = sign * w
				}
				if measured == [10]int{} || table[measured] != 0 {
					t.Fatal("single-unit collision")
				}
				table[measured] = sign * (i + 1)
			}
		}
		for i, key := range cols {
			for sign := -1; sign <= 1; sign += 2 {
				var measured [10]int
				for j, w := range key {
					measured[j] = sign * w
				}
				if table[measured] != sign*(i+1) {
					t.Fatal("wrong single-unit location")
				}
				a, c := sign, 0
				if i%2 == 1 {
					a, c = 0, sign
				}
				// For arbitrary provisional r,s,h, changing them by
				// these amounts must leave the packed value unchanged.
				if b*a+b*(b*c-a)+b*b*(-c) != 0 {
					t.Fatal("packed value changed")
				}
			}
		}
		// A lookup alone is insufficient. If two consecutive a weights
		// satisfy u_next=m*u, then (1-m,1) mimics the unit (1,0).
		// Both are realizable by (x,y,h)=(195*a,-a,0) with packed z=0.
		// Check the candidate coordinate with one dot, or bound its
		// magnitude by m-2. Then the true minus proposed digits all
		// have magnitude <=m-1 and zero syndrome implies equality.
		i := 4
		if m == 4 {
			i = 6
		}
		if (1-m)*u[i]+u[i+2] != u[i] {
			t.Fatal("missing false-single example")
		}
		t.Logf("m=%d triples=%d checks=%d total checks=%d signed unit keys=%d", m, len(cols)/2, rows, rows*tc.blocks, len(table))
	}
}
