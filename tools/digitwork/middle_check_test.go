package digitwork

import (
	"math/big"
	"math/bits"
	"math/rand"
	"testing"
)

// The input digit bounds are support counts, not probabilistic cutoffs.
// Row i has Z = x + b*(y+c*h). The two carries are a and q:
// (x-r, y-s, h-t) = (b*a, c*q-a, -q).
type middleLayout struct {
	k, bound, b, c, m, d, e, v int
}

// [0] is valid even for fully dense inputs. [1] is a longer packet
// admitted only if all its input rows pass the support bound.
var middlePairs = [][2]middleLayout{
	{{512, 512, 176, 176, 4, 2, 3, 16}, {512, 466, 189, 189, 3, 3, 4, 27}},
	{{640, 640, 150, 150, 5, 2, 3, 25}, {640, 466, 189, 189, 3, 3, 4, 27}},
	{{768, 768, 144, 144, 6, 2, 2, 37}, {768, 573, 165, 176, 4, 2, 3, 16}},
	{{896, 896, 128, 128, 8, 1, 2, 9}, {896, 666, 166, 150, 5, 2, 3, 25}},
	{{1024, 1024, 126, 126, 9, 1, 2, 9}, {1024, 782, 147, 144, 6, 2, 2, 37}},
	{{1152, 1152, 119, 121, 11, 1, 2, 12}, {1152, 853, 132, 147, 7, 2, 2, 49}},
}

func middleAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func middleCenter(x, b int) int {
	r := x % b
	if 2*r >= b {
		r -= b
	} else if 2*r < -b {
		r += b
	}
	return r
}

func middlePow(m, d int) int {
	t := 1
	for range d {
		t *= m
	}
	return t
}

func (p middleLayout) weight(i int) int {
	w := middlePow(p.m, i)
	if i >= p.d {
		w *= p.v
	}
	return w
}

// In production these constants can be precomputed once per layout.
func (p middleLayout) inverse() int {
	u := p.c / middlePow(p.m, p.d)
	for x := 1; x < p.v; x++ {
		if u*x%p.v == 1 {
			return x
		}
	}
	panic("invalid middle check")
}

type middleDigits [3]int

func middleSplit(z, b, c int) middleDigits {
	r := middleCenter(z, b)
	y := (z - r) / b
	s := middleCenter(y, c)
	return middleDigits{r, s, (y - s) / c}
}

// The middle-only check is injective at zero. A nonzero difference
// may have several preimages. Try the one with small balanced carries.
func (p middleLayout) candidate(diff int, guess, support []middleDigits) ([]middleDigits, bool) {
	h := middlePow(p.m, p.d)
	a := middleCenter(-diff, h)
	q := middleCenter(((diff+a)/h%p.v)*p.inverse(), p.v)
	rest := (diff + a - p.c*q) / (h * p.v)
	a2 := middleCenter(-rest, p.c)
	q2 := (rest + a2) / p.c
	out := make([]middleDigits, len(guess))
	remaining := diff
	for i, old := range guess {
		if i == p.d {
			if a != 0 || q != 0 {
				return nil, false
			}
			a, q = a2, q2
		}
		x, y := middleCenter(a, p.m), middleCenter(q, p.m)
		if 2*middleAbs(x) >= p.m || 2*middleAbs(y) >= p.m {
			return nil, false
		}
		a, q = (a-x)/p.m, (q-y)/p.m
		next := middleDigits{old[0] + p.b*x, old[1] - x + p.c*y, old[2] - y}
		if support[i][0]+middleAbs(next[0]) >= p.m*p.b ||
			support[i][1]+middleAbs(next[1])+p.m-1 >= p.m*p.c {
			return nil, false
		}
		remaining -= p.weight(i) * (next[1] - old[1])
		out[i] = next
	}
	return out, a == 0 && q == 0 && remaining == 0
}

// The oracle is called only on a rejected packet-column. The original
// packed value recovers the top digit without another dot product.
func (p middleLayout) repair(guess, support []middleDigits, check int, dot func(int, int) int) []middleDigits {
	diff := check
	for i, z := range guess {
		diff -= p.weight(i) * z[1]
	}
	if diff == 0 {
		return guess
	}
	if next, ok := p.candidate(diff, guess, support); ok {
		return next
	}
	out := make([]middleDigits, len(guess))
	for i, old := range guess {
		x, y := dot(i, 0), dot(i, 1)
		z := old[0] + p.b*(old[1]+p.c*old[2])
		out[i] = middleDigits{x, y, ((z-x)/p.b - y) / p.c}
	}
	return out
}

func TestMiddleCheckBounds(t *testing.T) {
	for _, pair := range middlePairs {
		fixed, fast := pair[0], pair[1]
		if fixed.bound != fixed.k || fast.k != fixed.k || fast.d+fast.e > 2*(fixed.d+fixed.e) {
			t.Fatal("invalid fallback", pair)
		}
		for _, p := range pair {
			h := middlePow(p.m, p.d)
			if p.c%h != 0 || p.v < h || p.c < middlePow(p.m, p.e) || p.inverse()*(p.c/h)%p.v != 1 {
				t.Fatal("invalid separation", p)
			}
			limit := p.bound
			if limit*(1+p.b+p.b*p.c) > (1<<24)-512 ||
				limit+p.b/2+4 >= p.m*p.b || limit+p.c/2+4+p.m-1 >= p.m*p.c {
				t.Fatal("main bound", p)
			}
			weight := 0
			for i := 0; i < p.d+p.e; i++ {
				weight += p.weight(i)
			}
			if weight*limit > 1<<24 || weight*(p.c/2+4) > 1<<24 {
				t.Fatal("check bound", p)
			}
			// Cover all possible signed totals, independently of which
			// combinations of individual carries happen to be attainable.
			for side, n := range []int{p.d, p.e} {
				r := middlePow(p.m, n) - 1
				for a := -r; a <= r; a++ {
					for q := -r; q <= r; q++ {
						z := p.c*q - a
						zero := z == 0
						if side == 0 {
							zero = z%(h*p.v) == 0
						}
						if zero != (a == 0 && q == 0) {
							t.Fatal("zero collision", p, side, a, q)
						}
					}
				}
			}
			j := (512 + p.d + p.e - 1) / (p.d + p.e)
			t.Logf("K=%d S=%d L=%d J=%d main=%d check=%d", p.k, p.bound, weight, j, 512*int64(p.k)*1536, int64(j)*int64(p.k)*1536)
		}
	}
}

func TestMiddleCheckRepair(t *testing.T) {
	rng := rand.New(rand.NewSource(20270101))
	for _, pair := range middlePairs {
		for _, p := range pair {
			n := p.d + p.e
			weights := make([]middleDigits, n)
			want := make([]middleDigits, n)
			guess := make([]middleDigits, n)
			direct, small := 0, 0
			for trial := 0; trial < 96; trial++ {
				check := 0
				for i := range n {
					// Each integer in [-S,S] can be realized with that
					// support or less and the same all-ones right column.
					u := middleDigits{}
					for d := range 3 {
						u[d] = rng.Intn(2*p.bound+1) - p.bound
					}
					switch trial {
					case 0:
						u = middleDigits{}
					case 1:
						u = middleDigits{p.b/2 + 1, -p.c/2 - 3, 1}
					case 2:
						u = middleDigits{p.bound, p.bound, -p.bound}
					}
					if trial >= 3 && i >= 1+trial%n {
						u = middleDigits{} // zero-padded packet
					}
					weights[i] = middleDigits{middleAbs(u[0]), middleAbs(u[1]), middleAbs(u[2])}
					want[i] = u
					z := u[0] + p.b*(u[1]+p.c*u[2])
					guess[i] = middleSplit(z, p.b, p.c)
					check += p.weight(i) * u[1]
				}
				calls := 0
				got := p.repair(guess, weights, check, func(i, d int) int {
					calls++
					return want[i][d]
				})
				for i, v := range got {
					if v != want[i] {
						t.Fatalf("%+v trial=%d group=%d got=%v want=%v", p, trial, i, v, want[i])
					}
				}
				if calls > 0 {
					direct++
				} else if trial == 1 {
					small++
				}
			}
			if direct == 0 || small == 0 {
				t.Fatal("missing repair branch", p, direct, small)
			}
		}
	}
}

func TestMiddleCheckAmbiguousTotals(t *testing.T) {
	// 2 and (-1)+3 have the same total. Using <= instead of < in
	// the post-repair guard would accept a different vector here.
	p := middlePairs[1][1]
	guess := make([]middleDigits, p.d+p.e)
	support := make([]middleDigits, len(guess))
	support[0], support[1] = middleDigits{378, 2, 0}, middleDigits{190, 2, 0}
	want := make([]middleDigits, len(guess))
	want[0] = middleDigits{378, -2, 0}
	// Z_i=0 throughout. Support on row 1 can cancel in pairs.
	if _, ok := p.candidate(-2, guess, support); ok {
		t.Fatal("accepted the alias (-1,1)")
	}
	got := p.repair(guess, support, -2, func(i, d int) int { return want[i][d] })
	for i := range want {
		if got[i] != want[i] {
			t.Fatal("wrong direct fallback", got)
		}
	}
}

// The eight-term check uses six middle values and two high values.
const middleSixBase = 164

var middleSixC = [6]int{176, 176, 176, 178, 178, 176}
var middleSixBeta = [6]int{1, 4, 4096, 5888, 23552, 16384}
var middleSixGamma = [6]int{0, 0, 0, -512, -2048, 0}

func middleSixCoefficients() [12]int {
	var w [12]int
	for i, c := range middleSixC {
		w[2*i] = -middleSixBeta[i]
		w[2*i+1] = c*middleSixBeta[i] - middleSixGamma[i]
	}
	return w
}

func middleSixCheck(v [6]middleDigits) int {
	total := 0
	for i, x := range v {
		total += middleSixBeta[i]*x[1] + middleSixGamma[i]*x[2]
	}
	return total
}

// Each coefficient is an odd integer times a different power of four.
// Removing the first nonzero carry also fixes the incoming carry of its
// successor. A single residue query (or one direct dot) suffices per step.
func middleSixRepair(v, support [6]middleDigits, check int, dot func(int, int) int) ([6]middleDigits, int) {
	coef := middleSixCoefficients()
	var order [12]int
	for k, x := range coef {
		order[bits.TrailingZeros(uint(x))/2] = k
	}
	diff := check - middleSixCheck(v)
	steps := 0
	for diff != 0 {
		steps++
		j := bits.TrailingZeros(uint(diff)) / 2
		if j >= 12 || steps > 12 {
			panic("invalid carry position")
		}
		k := order[j]
		i, d := k/2, k%2
		base := middleSixBase
		if d == 1 {
			base = middleSixC[i]
		}
		// Reduce before multiplying, including on 32-bit targets.
		r := ((diff >> (2 * j)) & 3) * ((coef[k] >> (2 * j)) & 3) % 4
		x := middleCenter(v[i][d]+base*r, 4*base)
		if middleAbs(x)+support[i][d] >= 4*base {
			x = dot(i, d)
		}
		a := (x - v[i][d]) / base
		if a == 0 || middleAbs(a) > 3 || a*base != x-v[i][d] {
			panic("invalid carry")
		}
		v[i][d] = x
		v[i][d+1] -= a
		diff -= coef[k] * a
	}
	return v, steps
}

func TestMiddleCheckEightTerms(t *testing.T) {
	w := middleSixCoefficients()
	used, provisional := 0, 0
	for k, x := range w {
		v := bits.TrailingZeros(uint(x))
		if v >= 24 || v%2 != 0 || used&(1<<v) != 0 ||
			k%2 == 1 && v <= bits.TrailingZeros(uint(w[k-1])) {
			t.Fatalf("weight %d=%d v2=%d", k, x, v)
		}
		used |= 1 << v
	}
	for i, c := range middleSixC {
		if 569*(1+164*(1+c)) > (1<<24)-512 || 569+164/2+4 >= 4*164 || 569+c/2+4+3 >= 4*c {
			t.Fatal("digit bound", i)
		}
		provisional += middleSixBeta[i]*(c/2+4) + middleAbs(middleSixGamma[i])*(569+3)
	}
	if used != 0x555555 || provisional > 6107345 {
		t.Fatal("coefficient coverage", used, provisional)
	}
	rng := rand.New(rand.NewSource(768))
	seen := 0
	for trial := 0; trial < 300; trial++ {
		var want, support, guess [6]middleDigits
		nonzero := 0
		for i, c := range middleSixC {
			for d := 0; d < 3; d++ {
				x := rng.Intn(1139) - 569
				if trial < 12 {
					x = 0
					if 2*i+d == trial && d < 2 {
						x = 2 * []int{164, c}[d]
					}
				}
				want[i][d] = x
				support[i][d] = middleAbs(x)
			}
			x, y, h := want[i][0], want[i][1], want[i][2]
			v := middleSplit(x+164*(y+c*h), 164, c)
			guess[i] = v
			if x != v[0] {
				nonzero++
			}
			if h != v[2] {
				nonzero++
			}
		}
		got, steps := middleSixRepair(guess, support, middleSixCheck(want), func(i, d int) int {
			seen++
			return want[i][d]
		})
		if got != want || steps != nonzero {
			t.Fatal("repair", trial, steps, nonzero, got, want)
		}
	}
	if seen == 0 {
		t.Fatal("no ambiguous representative")
	}
}

// Actual ternary matrices, with the supporting check row built before
// each product. Rejecting a six-group layout splits only this packet.
func TestMiddleCheckMatrix(t *testing.T) {
	const k = 768
	rng := rand.New(rand.NewSource(611))
	for trial := 0; trial < 4; trial++ {
		var a [6][3][k]int
		var support [6]middleDigits
		var aux [k]int
		norm, peak := 0, 0
		for l := range k {
			for i := range a {
				for d := range 3 {
					x := 0
					switch trial {
					case 0: // nonzero high terms and multiple carries
						if l < 240 {
							x = 1
						}
					case 1: // the norm alone fails
						if l < 569 && d > 0 {
							x = 3 - 2*d
						}
					case 2: // the support alone fails
						if d == 0 {
							x = 1
						}
					case 3:
						if l < 315 {
							x = rng.Intn(3) - 1
						}
					}
					a[i][d][l] = x
					support[i][d] += middleAbs(x)
					peak = max(peak, support[i][d])
				}
				aux[l] += middleSixBeta[i]*a[i][1][l] + middleSixGamma[i]*a[i][2][l]
			}
			norm += middleAbs(aux[l])
		}
		if (norm > 1<<24) != (trial == 1) || (peak > 569) != (trial == 2) {
			t.Fatal("unexpected admission", trial, peak, norm)
		}
		for col := 0; col < 4; col++ {
			var right [k]int
			for l := range k {
				switch col {
				case 0:
					right[l] = 1
				case 1:
					right[l] = -1
				case 2:
					right[l] = rng.Intn(3) - 1
				}
			}
			dot := func(i, d int) int {
				total := 0
				for l, v := range right {
					total += a[i][d][l] * v
				}
				return total
			}
			// Confirm that each partial sum stays exact in binary32.
			mul := func(left [k]int) int {
				total := 0
				var f float32
				for l, v := range right {
					total += left[l] * v
					f += float32(left[l]) * float32(v)
					if int(f) != total || middleAbs(total) > 1<<24 {
						t.Fatal("inexact product", trial, l)
					}
				}
				return total
			}
			split := func(i, b, c int) middleDigits {
				var left [k]int
				for l := range left {
					left[l] = a[i][0][l] + b*(a[i][1][l]+c*a[i][2][l])
				}
				return middleSplit(mul(left), b, c)
			}
			var got [6]middleDigits
			if peak <= 569 && norm <= 1<<24 {
				var guess [6]middleDigits
				for i, c := range middleSixC {
					guess[i] = split(i, 164, c)
				}
				got, _ = middleSixRepair(guess, support, mul(aux), dot)
			} else {
				p := middlePairs[2][0]
				for first := 0; first < 6; first += p.d + p.e {
					guess := make([]middleDigits, p.d+p.e)
					w := make([]middleDigits, len(guess))
					var check [k]int
					for i := range guess {
						if first+i >= 6 {
							break
						}
						guess[i] = split(first+i, p.b, p.c)
						w[i] = support[first+i]
						for l := range check {
							check[l] += p.weight(i) * a[first+i][1][l]
						}
					}
					part := p.repair(guess, w, mul(check), func(i, d int) int {
						if first+i >= 6 {
							return 0
						}
						return dot(first+i, d)
					})
					copy(got[first:], part)
				}
			}
			for i, row := range got {
				for d, x := range row {
					if x != dot(i, d) {
						t.Fatal("matrix mismatch", trial, col, i, d)
					}
				}
			}
		}
	}
}

// Strict upper tails without independence assumptions across outputs.
// We count support weights using C(K,w) * 2^w / 3^K.
func middleSupportTail(k, s int) *big.Rat {
	sum := new(big.Int)
	for w := s + 1; w <= k; w++ {
		a := new(big.Int).Binomial(int64(k), int64(w))
		sum.Add(sum, a.Lsh(a, uint(w)))
	}
	return new(big.Rat).SetFrac(sum, new(big.Int).Exp(big.NewInt(3), big.NewInt(int64(k)), nil))
}

func TestMiddleCheckSupport(t *testing.T) {
	for i, pair := range middlePairs {
		p := pair[1]
		tail := middleSupportTail(p.k, p.bound)
		rows := new(big.Rat).Mul(tail, big.NewRat(1536, 1))
		cap, _ := new(big.Rat).SetString([]string{"3.53e-36", "0.5282", "0.001131", "0.000420", "7.30e-9", "0.00003731"}[i])
		if rows.Cmp(cap) > 0 {
			t.Fatal("support bound", p, rows.FloatString(12))
		}
	}

	// Chernoff bound with z=1253/1250 and the exact distribution of
	// T=|16Y2+23Y3+92Y4+64Y5-2H3-8H4|, before admitting a packet.
	var counts [206]int
	for code := 0; code < 729; code++ {
		q, x := code, 0
		for _, w := range []int{16, 23, 92, 64, -2, -8} {
			x += (q%3 - 1) * w
			q /= 3
		}
		counts[middleAbs(x)]++
	}
	pow := func(x, n int64) *big.Int {
		return new(big.Int).Exp(big.NewInt(x), big.NewInt(n), nil)
	}
	num := new(big.Int)
	for j, count := range counts {
		a := new(big.Int).Mul(pow(1253, int64(j)), pow(1250, int64(205-j)))
		num.Add(num, a.Mul(a, big.NewInt(int64(count))))
	}
	den := new(big.Int).Mul(pow(1253, 85), pow(1250, 120))
	den.Mul(den, big.NewInt(729))
	if new(big.Rat).SetFrac(num, den).Cmp(big.NewRat(992278163, 1000000000)) >= 0 {
		t.Fatal("moment bound")
	}
	n := new(big.Int).Mul(pow(992278163, 768), pow(1250, 242))
	d := new(big.Int).Mul(pow(1000000000, 768), pow(1253, 242))
	prob := new(big.Rat).SetFrac(n, d)
	if prob.Cmp(big.NewRat(1454, 1000000)) >= 0 {
		t.Fatal("auxiliary norm bound")
	}
	extra := new(big.Rat).Mul(middleSupportTail(768, 569), big.NewRat(1536, 1))
	extra.Add(extra, new(big.Rat).Mul(prob, big.NewRat(86, 1)))
	if extra.Cmp(big.NewRat(131, 1000)) >= 0 {
		t.Fatal("expected extra checks", extra.FloatString(12))
	}
}

// Twice a one-sided tail. The polynomial encodes 1-AB for the
// ordinary dot and 2-|A|-AB for the support-dependent guard.
func middleTail(k, threshold int, withWeight bool) *big.Rat {
	b, c, limit := 5, 2, k-threshold
	if withWeight {
		b, c, limit = 2, 5, 2*k-threshold
	}
	if limit < 0 {
		return new(big.Rat)
	}
	// g=f^k satisfies f g'=k f' g. Only the previous two
	// coefficients are needed for f=2+bX+cX^2.
	prev := new(big.Int)
	cur := new(big.Int).Lsh(big.NewInt(1), uint(k))
	sum := new(big.Int).Set(cur)
	next, tmp, rem := new(big.Int), new(big.Int), new(big.Int)
	for i := 1; i <= limit; i++ {
		next.Mul(cur, tmp.SetInt64(int64(b*(k-i+1))))
		next.Add(next, tmp.Mul(prev, tmp.SetInt64(int64(c*(2*k-i+2)))))
		next.QuoRem(next, tmp.SetInt64(int64(2*i)), rem)
		if rem.Sign() != 0 {
			panic("inexact tail recurrence")
		}
		sum.Add(sum, next)
		prev, cur, next = cur, next, prev
	}
	den := new(big.Int).Exp(big.NewInt(9), big.NewInt(int64(k)), nil)
	return new(big.Rat).SetFrac(sum.Lsh(sum, 1), den)
}

func TestMiddleCheckDirectWork(t *testing.T) {
	for i, pair := range middlePairs {
		total := new(big.Rat)
		var fixed *big.Rat
		for j, p := range pair {
			g := (p.m - 1) / 2
			tail := middleTail(p.k, (g+1)*p.b-(p.b/2+4), false)
			tail.Add(tail, middleTail(p.k, (g+1)*p.c-(p.c/2+4)-g, false))
			tail.Add(tail, middleTail(p.k, p.m*p.b, true))
			tail.Add(tail, middleTail(p.k, p.m*p.c-(p.m-1), true))
			tail.Mul(tail, big.NewRat(2*int64(p.d+p.e)*512*1536, 1))
			total.Add(total, tail)
			if j == 0 {
				fixed = tail
			}
		}
		cap, _ := new(big.Rat).SetString([]string{"4.45e-24", "0.001215", "0.001397", "0.021313", "0.000262", "0.21021"}[i])
		if total.Cmp(cap) >= 0 {
			t.Fatal("direct bound", pair[0].k, total.FloatString(30))
		}
		if pair[0].k == 768 {
			six := middleTail(768, 4*164, true)
			six.Add(six, middleTail(768, 4*176, true))
			six.Mul(six, big.NewRat(512*1536, 1))
			six.Add(six, fixed)
			if six.Cmp(big.NewRat(418, 1000000)) >= 0 {
				t.Fatal("six-group direct bound", six)
			}
		}
	}
}
