package digitwork

import (
	"math"
	"math/rand"
	"sort"
	"testing"
)

// The three independent digit bounds are (a,m,h), the spacings 1,b,b*c.
type mixedBox struct{ a, m, h, b, c int }

func (v mixedBox) z() int { return v.a + v.b*(v.m+v.c*v.h) }

// The certificate covers a rounded binary32 product as well as a fused product.
// For the searched coefficients d<2^18, 24-bit reciprocal significands and
// Z<=2^24, d*u is exact in binary64. 1-d*u is a dyadic with at most 18
// significant bits, so the error term times Z has at most 42 bits.
// All comparisons in the search are exact in binary64.
func mixedQuotient(z, d, remainder int) bool {
	if z > 1<<24 || d < 1 || d >= 1<<18 || 2*remainder >= d {
		return false
	}
	u := float64(1 / float32(d))
	_, e := math.Frexp(float64(z) * u)
	return e <= 21 && float64(z)*math.Abs(1-float64(d)*u)+math.Ldexp(float64(d), e-25) < float64(d)/2-float64(remainder)
}

func (v mixedBox) certified(serial bool) bool {
	if !mixedQuotient(v.z(), v.b, v.a) {
		return false
	}
	if serial {
		return mixedQuotient(v.m+v.c*v.h, v.c, v.m)
	}
	return mixedQuotient(v.z(), v.b*v.c, v.a+v.b*v.m)
}

// h is the maximum of all M row weights. Either low orientation is permitted.
// Search just the indicated 4 x 4 grid, not all conceivable binary32 decoders.
func mixedHeads(a, m int) [3]int {
	best := [3]int{((1<<25+1)/(2*a+1)/(2*m+1) - 1) / 2, 0, 0}
	for _, cross := range [][2]int{{a, m}, {m, a}} {
		x, y := cross[0], cross[1]
		for b := 2*x + 1; b <= 2*x+4; b++ {
			for c := 2*y + 1; c <= 2*y+4; c++ {
				top := (1<<24 - x - b*y) / (b * c)
				for k, serial := range []bool{true, false} {
					i := k + 1
					lo, hi := max(m-1, best[i]), top
					for lo < hi {
						h := (lo + hi + 1) / 2
						if (mixedBox{x, y, h, b, c}).certified(serial) {
							lo = h
						} else {
							hi = h - 1
						}
					}
					if lo >= m {
						best[i] = max(best[i], lo)
					}
				}
			}
		}
	}
	return best
}

// W ~ Bin(k,2/3). The last CDF value is set to one, avoiding roundoff in the tail.
func mixedWeights(k int) []float64 {
	w := make([]float64, k+1)
	w[0] = 1
	for i := 0; i < k; i++ {
		for j := i + 1; j > 0; j-- {
			w[j] = w[j]/3 + 2*w[j-1]/3
		}
		w[0] /= 3
	}
	return w
}

func mixedCDF(w []float64) []float64 {
	p := make([]float64, len(w))
	f := 0.0
	for j, x := range w {
		f += x
		p[j] = min(1, f)
	}
	p[len(p)-1] = 1
	return p
}

// F(a,m,h)=Pr(W_(R)<=a, W_(2R)<=m, W_(3R)<=h). Conditional on n rows <=m,
// their number <=a is Bin(n,p). Update g(n)=Pr(Bin(n,p)>=R) by the mass of
// first reaching R successes at trial n. The other 3R-n rows must be in (m,h].
func mixedOrder(f []float64, r, a, m, h int) float64 {
	h = min(h, len(f)-1)
	m = min(h, m)
	a = min(a, m)
	if a < 0 || f[m] == 0 {
		return 0
	}
	p := f[a] / f[m]
	mass := math.Pow(p, float64(r))
	g, choose, sum := mass, 1.0, 0.0
	for n := r + 1; n <= 3*r; n++ {
		mass *= float64(n) * (1 - p) / float64(n-r)
		g += mass * float64(r) / float64(n)
		if n < 2*r {
			continue
		}
		if n == 2*r {
			for j := 1; j <= r; j++ {
				choose *= float64(3*r-j+1) / float64(j)
			}
		} else {
			choose *= float64(3*r-n+1) / float64(n)
		}
		sum += choose * math.Pow(f[h]-f[m], float64(3*r-n)) * math.Pow(f[m], float64(n)) * g
	}
	return sum
}

func mixedPrediction(k int) (ans [3]float64, covered float64) {
	const r = 128
	f := mixedCDF(mixedWeights(k))
	F := func(a, m, h int) float64 { return mixedOrder(f, r, a, m, h) }
	atom := func(a, m, h int) float64 {
		return F(a, m, h) - F(a-1, m, h) - F(a, m-1, h) + F(a-1, m-1, h)
	}
	// The mass outside this rectangle is explicitly checked by the caller.
	center := (2*k + 1) / 3
	for a := center - 8; a <= center+2; a++ {
		for m := max(a, center-2); m <= center+8; m++ {
			covered += atom(a, m, k)
			for i, h := range mixedHeads(a, m) {
				if h >= m {
					ans[i] += atom(a, m, h)
				}
			}
		}
	}
	return
}

// L is the least number of nonzeros removed when rows can be assigned to
// capacities a,m,h, R rows at each. For level t, X~Bin(3R,Pr(W>=t)).
// Each excess nonzero costs one signed row addition of length N.
func mixedExcess(w []float64, r int, v mixedBox) float64 {
	p, sum := 0.0, 0.0
	for t := len(w) - 1; t >= 1; t-- {
		p = min(1, p+w[t])
		s := 0
		for _, d := range []int{v.a, v.m, v.h} {
			if d >= t {
				s += r
			}
		}
		if s == 3*r {
			continue
		}
		if s == 0 {
			sum += float64(3*r) * p
			continue
		}
		choose := 1.0
		for j := 0; j <= 3*r; j++ {
			if j > s {
				sum += float64(j-s) * choose * math.Pow(p, float64(j)) * math.Pow(1-p, float64(3*r-j))
			}
			choose *= float64(3*r-j) / float64(j+1)
		}
	}
	return sum
}

func TestMixedPrediction(t *testing.T) {
	for _, x := range []struct {
		k    int
		want [3]float64
	}{
		{224, [3]float64{.999989559, .999985745, .999973860}},
		{228, [3]float64{.986062743, .985433433, .976811509}},
		{230, [3]float64{.854111813, .794957157, .770725193}},
		{232, [3]float64{.341033811, .207265034, .176725289}},
		{234, [3]float64{.006164829, .002720112, .001054098}},
	} {
		got, covered := mixedPrediction(x.k)
		if math.Abs(covered-1) > 1e-9 {
			t.Fatal(x.k, covered)
		}
		for j, v := range got {
			if math.Abs(v-x.want[j]) > 1e-8 {
				t.Fatal(x.k, got, x.want)
			}
		}
		t.Logf("K=%d integer, serial, parallel %v mass %.13g", x.k, got, covered)
	}
}

func TestMixedExcess(t *testing.T) {
	for _, x := range []struct {
		k    int
		v    mixedBox
		want float64
	}{
		{224, mixedBox{149, 155, 179, 300, 311}, .002917525475},
		{228, mixedBox{150, 156, 176, 302, 313}, .166796449634},
		{230, mixedBox{151, 157, 174, 304, 315}, 1.17581509641},
		{232, mixedBox{152, 158, 172, 306, 317}, 6.31481676013},
		{234, mixedBox{153, 159, 170, 308, 319}, 26.3313528277},
		{240, mixedBox{160, 160, 161, 322, 322}, 989.410809530},
		{288, mixedBox{160, 160, 161, 322, 322}, 12160.032491605},
		{320, mixedBox{160, 160, 161, 322, 322}, 20352.000000208},
		{321, mixedBox{160, 160, 161, 322, 322}, 20608},
	} {
		if !x.v.certified(true) {
			t.Fatal(x.v)
		}
		got := mixedExcess(mixedWeights(x.k), 128, x.v)
		if math.Abs(got-x.want) > 1e-5 {
			t.Fatal(x.k, got, x.want)
		}
		t.Logf("K=%d E[L]=%.10f E[adds]=%.7f MAC+adds/output=%.7f vs pair %.7f", x.k, got, got*384, float64(x.k)/3+got/384, float64(x.k)/2)
	}
}

func mixedRound(z, d int, fused bool) int {
	const bias = float32(1.5 * (1 << 23))
	u := 1 / float32(d)
	if fused {
		return int(float32(math.FMA(float64(z), float64(u), float64(bias))) - bias)
	}
	return int(float32(float32(float32(z)*u)+bias) - bias)
}

func mixedDecode(v mixedBox, z int, serial, fused bool) [3]int {
	p := mixedRound(z, v.b, fused)
	var q int
	if serial {
		q = mixedRound(p, v.c, fused)
	} else {
		q = mixedRound(z, v.b*v.c, fused)
	}
	return [3]int{z - v.b*p, p - v.c*q, q}
}

func TestMixedBoundaries(t *testing.T) {
	for _, v := range []mixedBox{{149, 155, 178, 300, 312}, {150, 156, 176, 302, 313}, {151, 157, 174, 304, 315}, {152, 158, 172, 306, 317}, {160, 160, 161, 322, 322}} {
		if !v.certified(true) {
			t.Fatal(v)
		}
		for _, serial := range []bool{false, true} {
			if !v.certified(serial) {
				continue
			}
			for _, fused := range []bool{false, true} {
				for h := -v.h; h <= v.h; h++ {
					for _, m := range []int{-v.m, -v.m + 1, -1, 0, 1, v.m - 1, v.m} {
						for _, a := range []int{-v.a, -v.a + 1, -1, 0, 1, v.a - 1, v.a} {
							z := a + v.b*(m+v.c*h)
							if got := mixedDecode(v, z, serial, fused); got != [3]int{a, m, h} {
								t.Fatal(v, z, got)
							}
						}
					}
				}
			}
		}
	}
	if !(mixedBox{149, 155, 178, 300, 312}).certified(false) {
		t.Fatal("parallel example")
	}
	if (mixedBox{160, 160, 160, 321, 321}).certified(true) || mixedRound(16537439, 321, false) != 51518 {
		t.Fatal("missed a real double rounding error")
	}
}

// Stable sort gives capacity labels. For every anchor, use its label in its
// own group. Fill free slots per digit from the sorted nonanchors.
func mixedLayout(w []int) [][3]int {
	r := len(w) / 3
	idx := make([]int, len(w))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool { return w[idx[i]] < w[idx[j]] })
	out := make([][3]int, r)
	for i := range out {
		out[i] = [3]int{-1, -1, -1}
	}
	for i, row := range idx {
		if row >= 2*r {
			out[row-2*r][i/r] = row
		}
	}
	next := [3]int{}
	for i, row := range idx {
		if row >= 2*r {
			continue
		}
		d := i / r
		for out[next[d]][d] != -1 {
			next[d]++
		}
		out[next[d]][d] = row
	}
	return out
}

// Validate the CDF and expected minimum against all 3^6 weight vectors
// for six independent rows, each with two ternary entries.
func TestMixedTiny(t *testing.T) {
	v := mixedBox{0, 1, 2, 0, 0}
	f := mixedCDF(mixedWeights(2))
	var prob [3][3][3]float64
	total := 0.0
	for code := 0; code < 729; code++ {
		w := make([]int, 6)
		p, x := 1.0, code
		for i := range w {
			w[i] = x % 3
			x /= 3
			p *= []float64{1.0 / 9, 4.0 / 9, 4.0 / 9}[w[i]]
		}
		layout := mixedLayout(w)
		seen := 0
		loss := 0
		for i, g := range layout {
			anchor := false
			for d, row := range g {
				anchor = anchor || row == 4+i
				seen |= 1 << row
				loss += max(0, w[row]-d)
			}
			if !anchor {
				t.Fatal(w, layout)
			}
		}
		if seen != 63 {
			t.Fatal(w, layout)
		}
		sort.Ints(w)
		if loss != w[0]+w[1]+max(0, w[2]-1)+max(0, w[3]-1) {
			t.Fatal(w, loss)
		}
		total += p * float64(loss)
		for a := w[1]; a < 3; a++ {
			for m := w[3]; m < 3; m++ {
				for h := w[5]; h < 3; h++ {
					prob[a][m][h] += p
				}
			}
		}
	}
	for a := 0; a < 3; a++ {
		for m := 0; m < 3; m++ {
			for h := 0; h < 3; h++ {
				if x := mixedOrder(f, 2, a, m, h); math.Abs(x-prob[a][m][h]) > 1e-12 {
					t.Fatal(a, m, h, x, prob[a][m][h])
				}
			}
		}
	}
	if got := mixedExcess(mixedWeights(2), 2, v); math.Abs(got-total) > 1e-12 {
		t.Fatal(got, total)
	}
}

func TestMixedCorrection(t *testing.T) {
	const r, k, n = 8, 232, 19
	v := mixedBox{152, 158, 172, 306, 317}
	rng := rand.New(rand.NewSource(932))
	for _, dense := range []bool{false, true} {
		var a [3 * r][k]int
		var b [k][n]int
		w := make([]int, 3*r)
		for i := range a {
			for j := range a[i] {
				a[i][j] = rng.Intn(3) - 1
				if dense {
					a[i][j] = 1
				}
				if a[i][j] != 0 {
					w[i]++
				}
			}
		}
		for i := range b {
			for j := range b[i] {
				b[i][j] = rng.Intn(3) - 1
				if dense {
					b[i][j] = 1
				}
			}
		}
		layout := mixedLayout(w)
		var out [3 * r][n]int
		for i, g := range layout {
			var packed [k]int
			var correction [3][n]int
			for d, row := range g {
				limit := [3]int{v.a, v.m, v.h}[d]
				factor := [3]int{1, v.b, v.b * v.c}[d]
				for u, x := range a[row] {
					if x == 0 {
						continue
					}
					if limit > 0 {
						packed[u] += x * factor
						limit--
						continue
					}
					for j, y := range b[u] {
						correction[d][j] += x * y
					}
				}
			}
			for j := range n {
				z := float32(0)
				for u, x := range packed {
					z += float32(x * b[u][j])
				}
				out[2*r+i][j] = int(z)
			}
			for j := range n {
				raw := out[2*r+i][j]
				x := mixedDecode(v, raw, true, false)
				for d, row := range g {
					out[row][j] = x[d] + correction[d][j]
				}
			}
		}
		for i := range a {
			for j := range n {
				want := 0
				for u, x := range a[i] {
					want += x * b[u][j]
				}
				if out[i][j] != want {
					t.Fatal(dense, i, j, out[i][j], want)
				}
			}
		}
	}
}
