package digitwork

import (
	"math"
	"sort"
	"testing"
)

// Two packed rows per six ordinary rows. The output is an integer, which
// must have been certified as exact before any of the decoding below.
const (
	postD4A     = 164
	postD4B     = 231
	postD4C     = postD4A * postD4B
	postD4K     = 1024
	postD4Pairs = (1536 / 6) * 1536
)

type postD4Point struct {
	x, y, h [2]int
}

func (p postD4Point) pack() [2]int {
	return [2]int{
		p.x[0] + postD4A*(p.y[0]-p.y[1]) + postD4C*p.h[0],
		p.x[1] + postD4A*(p.y[0]+p.y[1]) + postD4C*p.h[1],
	}
}

// Compare sums of E first, then sums of L. Both ignore the two high
// digits. L needs only a weighted column sum of A and the row sums of B.
func (p postD4Point) score() (e, l int) {
	for i := range p.x {
		e += p.x[i]*p.x[i] + p.y[i]*p.y[i]
	}
	return e, 2*p.y[0] + p.y[1]
}

func postD4Center(x, b int) int {
	r := x % b
	if r < -b/2 {
		r += b
	}
	if r > (b-1)/2 {
		r -= b
	}
	return r
}

// Given r in [-82,81] and s in [-115,115], the two channels have
// x=r+164n, v=s-n+231k, where v is y0-y1 or y0+y1. They must agree
// on the parity of v. For either prescribed parity, n=0 and a nearest
// k give 2x^2+v^2 <= 2*82^2+231^2. This excludes |n|>=2, then |k|>=2.
// Radius 2 is used only as an independent guard against a missed case.
func postD4Decode(z [2]int, radius int, fast bool) postD4Point {
	var r, s, h [2]int
	for i := range z {
		r[i] = postD4Center(z[i], postD4A)
		q := (z[i] - r[i]) / postD4A
		s[i] = postD4Center(q, postD4B)
		h[i] = (q - s[i]) / postD4B
	}
	// With |r|<=81 a unit change of n costs >=656 in 2x^2, while
	// reducing |s| by one saves at most 229. If the parities agree,
	// each channel can therefore take its individual minimum.
	if fast && r[0] != -82 && r[1] != -82 && (s[0]-s[1])%2 == 0 {
		return postD4Point{r, [2]int{(s[0] + s[1]) / 2, (s[1] - s[0]) / 2}, h}
	}
	var best postD4Point
	bestE, bestL := 1<<30, 0
	for n0 := -radius; n0 <= radius; n0++ {
		for n1 := -radius; n1 <= radius; n1++ {
			for k0 := -radius; k0 <= radius; k0++ {
				for k1 := -radius; k1 <= radius; k1++ {
					v0, v1 := s[0]-n0+231*k0, s[1]-n1+231*k1
					if (v0-v1)%2 != 0 {
						continue
					}
					p := postD4Point{
						x: [2]int{r[0] + 164*n0, r[1] + 164*n1},
						y: [2]int{(v0 + v1) / 2, (v1 - v0) / 2},
						h: [2]int{h[0] - k0, h[1] - k1},
					}
					if e, l := p.score(); e < bestE || e == bestE && l < bestL {
						best, bestE, bestL = p, e, l
					}
				}
			}
		}
	}
	return best
}

func TestPostD4Decode(t *testing.T) {
	// Two minima have equal E. L separates them without using h.
	a := postD4Point{x: [2]int{-82, 0}, y: [2]int{-115, 0}}
	b := postD4Point{x: [2]int{82, 0}, y: [2]int{0, -115}, h: [2]int{-1, 0}}
	ea, la := a.score()
	eb, lb := b.score()
	if a.pack() != b.pack() || ea != eb || la >= lb || postD4Decode(b.pack(), 1, true) != a {
		t.Fatal("expected a tie resolved by the linear score")
	}
	// For two minima the differences of n and k are at most two.
	// Twice their difference in L is 231*(k0+3k1)-(n0+3n1).
	for n0 := -2; n0 <= 2; n0++ {
		for n1 := -2; n1 <= 2; n1++ {
			for k0 := -2; k0 <= 2; k0++ {
				for k1 := -2; k1 <= 2; k1++ {
					if 231*(k0+3*k1) == n0+3*n1 && (n0 != 0 || n1 != 0 || k0 != 0 || k1 != 0) {
						t.Fatal("unresolved tie")
					}
				}
			}
		}
	}
	var values []int
	for _, r := range []int{-82, -81, -1, 0, 1, 80, 81} {
		for _, s := range []int{-115, -114, -1, 0, 1, 114, 115} {
			values = append(values, r+164*s)
		}
	}
	for _, u := range values {
		for _, v := range values {
			z := [2]int{u + 350*postD4C, v - 350*postD4C}
			got, want := postD4Decode(z, 1, true), postD4Decode(z, 2, false)
			if got != want || got.pack() != z {
				t.Fatalf("z=%v got %+v want %+v", z, got, want)
			}
		}
	}
}

// For a competitor difference d, an error requires 2<d,X> >= |d|^2,
// where X=(x0,x1,y0,y1). A tie is lost on just one sign of d.
// The decoded x and v are bounded by 246 and 347. Since the true x and
// v are bounded by 1024 and 2048, every possible difference has
// |n| <= floor((1024+246)/164)=7, |k| <= floor((2048+347+7)/231)=10.
func postD4Outer(t *testing.T) float64 {
	t.Helper()
	const theta = 9.0 / (8 * postD4K)
	counts := make(map[[4]int]int)
	outer := 0.0
	for n0 := -7; n0 <= 7; n0++ {
		for n1 := -7; n1 <= 7; n1++ {
			for k0 := -10; k0 <= 10; k0++ {
				for k1 := -10; k1 <= 10; k1++ {
					s := n0*n0 + n1*n1 + k0*k0 + k1*k1
					if s == 0 || s%2 != 0 {
						continue
					}
					v0, v1 := 231*k0-n0, 231*k1-n1
					d := [4]int{164 * n0, 164 * n1, (v0 + v1) / 2, (v1 - v0) / 2}
					if s == 2 {
						if 2*d[2]+d[3] == 0 {
							t.Fatalf("linear score fails on %v", d)
						}
						for i := range d {
							d[i] = max(d[i], -d[i])
						}
						sort.Ints(d[:])
						counts[d]++
						continue
					}
					// In one term B is zero with probability 1/3. Given
					// nonzero B the four signed left entries are independent.
					mgf, norm := 1.0, 0
					for _, v := range d {
						mgf *= (1 + 2*math.Cosh(theta*float64(v))) / 3
						norm += v * v
					}
					outer += math.Exp(postD4K*math.Log((1+2*mgf)/3) - theta*float64(norm)/2)
				}
			}
		}
	}
	want := map[[4]int]int{
		{0, 0, 0, 231}:     4,
		{0, 1, 164, 164}:   4,
		{0, 115, 115, 164}: 4,
		{0, 116, 116, 164}: 4,
		{0, 115, 116, 164}: 8,
	}
	if len(counts) != len(want) {
		t.Fatalf("unexpected nearest directions: %v", counts)
	}
	for d, n := range want {
		if counts[d] != n {
			t.Fatalf("direction %v count %d want %d", d, counts[d], n)
		}
	}
	return outer
}

func postD4Step(p []float64, weights [3]float64) []float64 {
	next := make([]float64, len(p)+2)
	for i, x := range p {
		for j, w := range weights {
			next[i+j] += w * x
		}
	}
	return next
}

// Distribution of a sum of w ternary terms, indexed from -w to w.
type postD4Tail []float64

func postD4Suffix(p []float64) postD4Tail {
	tail := make(postD4Tail, len(p))
	s := 0.0
	for i := len(p) - 1; i >= 0; i-- {
		s += p[i]
		tail[i] = s
	}
	return tail
}

func (s postD4Tail) at(x int) float64 {
	i := x + len(s)/2
	if i < 0 {
		return 1
	}
	if i >= len(s) {
		return 0
	}
	return s[i]
}

func postD4Ceil(a, b int) int {
	q := a / b
	if a%b > 0 {
		q++
	}
	return q
}

func TestPostD4ErrorBound(t *testing.T) {
	// Conditional on the support W of a right column, all four true
	// coordinates are independent sums of W uniform trits. Repeated
	// absolute coefficients can be grouped using a sum of 2W trits.
	const k = postD4K
	var bin [k + 1]float64
	bin[k] = math.Pow(2.0/3, k)
	for w := k; w > 0; w-- {
		bin[w-1] = bin[w] * float64(w) / float64(2*(k-w+1))
	}
	uniform := [3]float64{1.0 / 3, 1.0 / 3, 1.0 / 3}
	f, g := []float64{1}, []float64{1}
	near, slow, omitted := 0.0, 0.0, 0.0
	for w, pw := range bin {
		if w != 0 {
			f = postD4Step(f, uniform)
			g = postD4Step(postD4Step(g, uniform), uniform)
		}
		if w < 530 || w > 835 {
			omitted += pw
			continue
		}
		fw, gw := postD4Suffix(f), postD4Suffix(g)
		// If |x_i|<=81 and |y0 +/- y1|<=115, fast decoding applies.
		slow += pw * 4 * (fw.at(82) + gw.at(116))
		p := 4 * fw.at(116) // (231,0,0,0)
		for j, px := range f {
			x := j - w
			p += px * 4 * gw.at(postD4Ceil(26897-x, 164))
			// The two even squared lengths count ties in two of
			// the four directions and require strict inequality in two.
			p += px * 2 * (gw.at(postD4Ceil(26673-164*x, 115)) +
				gw.at(postD4Ceil(26674-164*x, 115)) +
				gw.at(postD4Ceil(26904-164*x, 116)) +
				gw.at(postD4Ceil(26905-164*x, 116)))
		}
		// (164,116,115,0). Charge the entire omitted mass of the
		// two truncated coordinates, in every one of the eight directions.
		mixed := 4 * fw.at(211)
		for x := -210; x <= 210; x++ {
			s := 0.0
			for y := -210; y <= 210; y++ {
				s += f[w+y] * fw.at(postD4Ceil(26789-164*x-116*y, 115))
			}
			mixed += f[w+x] * s
		}
		near += pw * (p + 8*mixed)
	}
	outer := postD4Outer(t)
	errors := postD4Pairs * (near + outer + omitted)
	slowPairs := postD4Pairs * (slow + omitted)
	t.Logf("near=%.12g outer=%.12g omitted=%.12g expected bad pairs <= %.10g slow pairs <= %.10g",
		near, outer, omitted, errors, slowPairs)
	// Regression tolerances for positive floating-point convolutions.
	// This is a union bound, not a lower bound on the error probability.
	if !(errors > 0.27698 && errors < 0.276990 && slowPairs > 205 && slowPairs < 205.77 &&
		outer > 4.220e-12 && outer < 4.221e-12 && omitted < 3e-23) {
		t.Fatal("unexpected lattice probability bound")
	}
}

func TestPostD4PrecisionBound(t *testing.T) {
	// A failure of the post-check implies W+|Z|+2(K-1)>2^25.
	// Bound the three small coefficients by 2*(1+2*164)*K. The
	// remaining sum consists of |h| +/- hB with weights (5,2,2)/9.
	const k = postD4K
	const threshold = ((1<<25)-2*(k-1)-2*(1+2*postD4A)*k)/postD4C + 1
	p := []float64{1}
	for i := 0; i < k; i++ {
		p = postD4Step(p, [3]float64{5.0 / 9, 2.0 / 9, 2.0 / 9})
	}
	tail := postD4Suffix(p)[threshold]
	failure := 2 * (2 * postD4Pairs) * tail // two signs, two packed rows
	t.Logf("threshold=%d full product rejection probability <= %.12g", threshold, failure)
	if threshold != 868 || !(failure > 3.304e-6 && failure < 3.305e-6) {
		t.Fatal("unexpected post-check bound")
	}
}
