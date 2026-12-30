// go run ./tools/centercheck/conditional > conditional.csv
// Add -all to include all 5472 small regression cases after the named rows.
//
// Independent finite oracle for the choice of S in INTERSECTION_LINEAR.md.
// No ring operations, dense matrix, performance tests or project imports.
// Masks are unsigned subsets of the active points. Low bit is decided first.
// Bit 1 puts a point in the later part. Ties choose the earlier part.
// Multiplicity is physical: round once per label, then multiply by copies.
//
// The named paper* rows use K=N^4, L=3^ceil(ceil(3 log2(N)/5)/2), p=min(1,256 log2(N)/N).
// At small N this is p=1. Also check N=4096, p=3/4 via symmetry (stderr).
// Other cases use test weights, but the same >N^2 test and N/8 < s <= N.
// The scaled variant uses integer weight 2*M_N before rounding and returns
// the original Z. Its guarantee is Z<=ceil(E[Z]). rounding_allowance is
// 2*sum(2^s-1-s), which is strictly below 2*M_N, for the unscaled variant.
// Exact here means exact conditional expectations, NOT the optimum over S.
package main

import (
	"encoding/csv"
	"fmt"
	"math/big"
	"math/bits"
	"os"
	"strconv"
)

func check(ok bool, what string) {
	if !ok {
		panic(what)
	}
}

func power(a int64, n int) int64 {
	z := int64(1)
	for i := 0; i < n; i++ {
		z *= a
	}
	return z
}

func pop(a int) int { return bits.OnesCount(uint(a)) }

type term struct {
	mask  int
	count int64
}

type params struct {
	N, k       int
	K, L, p, q int64 // probability p/q
}

func paper(N, k int) params {
	check(N >= 4 && N <= 4096 && pop(N) == 1, "N range")
	j := bits.TrailingZeros(uint(N))
	r := (3*j + 4) / 5
	p, q := int64(256*j), int64(N)
	if p >= q {
		p, q = 1, 1
	}
	for p%2 == 0 && q%2 == 0 {
		p, q = p/2, q/2
	}
	return params{N, k, power(int64(N), 4), power(3, (r+1)/2), p, q}
}

type oracle struct {
	params
	mult, D          []int64
	mean             [][]int64 // mean[i][prefix] has denominator q^(k-i)
	mass, bound, den int64
	best             int
}

// Directly sum f and g over global subsets, not local table contractions.
// For fixed T there are X(T)+Y(T) occurrences. It contributes to f iff
// T misses S, and to g iff D(T minus S) - D(T) equals one.
func enumerate(t params, X, Y []term) oracle {
	check(t.k > 0 && t.k <= 6 && t.N >= 4 && t.N <= 32 && pop(t.N) == 1, "small shape")
	check(0 <= t.p && t.p <= t.q && t.q <= 8 && pop(int(t.q)) == 1, "probability")
	n := 1 << t.k
	o := oracle{params: t, mult: make([]int64, n), D: make([]int64, n),
		mean: make([][]int64, t.k+1), den: power(t.q, t.k)}
	hit := make([]int64, n)
	for _, side := range [][]term{X, Y} {
		c := make([]int64, n)
		for _, w := range side {
			h := pop(w.mask)
			check(w.mask >= 0 && w.mask < n && 8*h > t.N && h <= t.N && w.count > 0, "label range")
			o.mult[w.mask] += w.count
			o.bound += 2 * w.count * (power(2, h) - 1 - int64(h))
			for a := 0; a < n; a++ {
				if a&w.mask == a {
					c[a] += w.count
				}
			}
		}
		for a, v := range c {
			hit[a] += v
			o.mass += v
			if v > int64(t.N*t.N) {
				o.D[a] = 1
			}
		}
	}
	check(o.mass > 0 && o.bound < 2*o.mass, "mass bound")
	check(t.K > 0 && t.L > 0 && t.K+t.L <= (1<<60)/o.mass/o.den/(2*o.mass), "int64 range")
	z := make([]int64, n)
	for s := range z {
		for a, v := range hit {
			if a&s == 0 {
				z[s] += t.K * v
			}
			z[s] += t.L * v * (o.D[a&^s] - o.D[a])
		}
		if z[s] < z[o.best] {
			o.best = s
		}
	}
	check(z[0] == t.K*o.mass, "Z(empty)")
	o.mean[t.k] = z
	for i := t.k - 1; i >= 0; i-- {
		o.mean[i] = make([]int64, 1<<i)
		for s := range o.mean[i] {
			o.mean[i][s] = (t.q-t.p)*o.mean[i+1][s] + t.p*o.mean[i+1][s|(1<<i)]
		}
	}
	var sum int64
	for s, v := range z {
		sum += v * power(t.p, pop(s)) * power(t.q-t.p, t.k-pop(s))
	}
	check(sum == o.mean[0][0], "mean numerator")
	return o
}

type state struct {
	mask        int
	mult, first int64
	tab         []int64
}

func (o oracle) initial(scale int64) []state {
	var a []state
	for u, v := range o.mult {
		if v == 0 {
			continue
		}
		b := state{mask: u, mult: v, first: scale * o.K}
		// Increasing numeric order interleaves 0/1 for the next active bit.
		for t := 0; t < len(o.D); t++ {
			if t&u == t {
				b.tab = append(b.tab, scale*o.L*o.D[t])
			}
		}
		a = append(a, b)
	}
	return a
}

// Commit just one exact step. No trial rounding is retained.
func (b *state) commit(late bool) {
	for i := 0; i < len(b.tab)/2; i++ {
		x, y := b.tab[2*i], b.tab[2*i+1]
		check(x >= y, "monotone D")
		if late {
			b.tab[i] = 2 * x
		} else {
			b.tab[i] = x + y
		}
	}
	b.tab = b.tab[:len(b.tab)/2]
	if !late {
		b.first *= 2
	}
}

// Try one branch with the paper's two upward roundings. Independently
// expand both true expectations before checking the separate error caps.
func (b state) trial(late bool, p, q int64) int64 {
	b.tab = append([]int64(nil), b.tab...)
	b.commit(late)
	r := bits.TrailingZeros(uint(len(b.tab)))
	den := power(q, r)
	wantFirst := b.first * power(2*q-p, r)
	var wantTab int64
	for j, v := range b.tab {
		wantTab += v * power(q-p, pop(j)) * power(q+p, r-pop(j))
	}
	for len(b.tab) > 1 {
		for i := 0; i < len(b.tab)/2; i++ {
			x, y := b.tab[2*i], b.tab[2*i+1]
			check(x >= y, "monotone trial")
			b.tab[i] = x + y + (p*(x-y)+q-1)/q
		}
		b.tab = b.tab[:len(b.tab)/2]
		b.first = 2*b.first - p*b.first/q
	}
	limit := (power(2, r) - 1) * den
	e, f := b.tab[0]*den-wantTab, b.first*den-wantFirst
	check(e >= 0 && e <= limit && f >= 0 && f <= limit, "per-term rounding error")
	return b.tab[0] + b.first
}

// Exact late-minus-early difference, numerator with denominator q^r.
// The difference table need not be monotone. Do not use unsigned x-y
// on subsequent contractions.
func (b state) difference(p, q int64) (int64, int) {
	u := make([]int64, len(b.tab)/2)
	for i := range u {
		u[i] = b.tab[2*i] - b.tab[2*i+1]
	}
	r := 0
	for len(u) > 1 {
		for i := 0; i < len(u)/2; i++ {
			u[i] = (q+p)*u[2*i] + (q-p)*u[2*i+1]
		}
		u = u[:len(u)/2]
		b.first *= 2*q - p
		r++
	}
	return u[0] - b.first, r
}

type decision struct {
	mask int
	cost int64
}

func (o oracle) choose(exact bool, scale int64) decision {
	a := o.initial(scale)
	selected := 0
	var paid int64
	for e := 0; e < o.k; e++ {
		bit := 1 << e
		bucket := make([]int64, o.k)
		last := 0
		var delta, limit int64
		for _, b := range a {
			if b.mask&bit == 0 {
				continue
			}
			limit += 2 * b.mult * int64(len(b.tab)/2-1)
			if exact {
				u, r := b.difference(o.p, o.q)
				bucket[r] += b.mult * u
				if r > last {
					last = r
				}
			} else {
				delta += b.mult * (b.trial(true, o.p, o.q) - b.trial(false, o.p, o.q))
			}
		}
		want := o.mean[e+1][selected|bit] - o.mean[e+1][selected]
		if exact {
			for i := 0; i <= last; i++ {
				delta = delta*o.q + bucket[i]
			}
			check(delta*power(o.q, o.k-e-1-last) == want*scale, "exact difference")
		}
		late := delta < 0
		before := o.mean[e][selected]
		if late {
			selected |= bit
		}
		increase := o.q*o.mean[e+1][selected] - before
		if exact {
			check(increase <= 0, "exact monotonicity")
		}
		check(increase*scale <= limit*power(o.q, o.k-e), "per-step increase")
		paid += limit
		for i := range a {
			if a[i].mask&bit != 0 {
				a[i].commit(late)
			}
		}
	}
	check(paid == o.bound, "sum of error allowances")
	z := o.mean[o.k][selected]
	expect := o.mean[0][0]
	check((z*o.den-expect)*scale <= o.bound*o.den, "total additive guarantee")
	if scale == 2*o.mass {
		check(z <= (expect+o.den-1)/o.den, "scaled guarantee")
	}
	return decision{selected, z}
}

type result struct {
	oracle
	opt, exact, rounded, scaled decision
}

func test(t params, x, y []term) result {
	o := enumerate(t, x, y)
	best := decision{o.best, o.mean[t.k][o.best]}
	return result{o, best, o.choose(true, 1), o.choose(false, 1), o.choose(false, 2*o.mass)}
}

func (r result) totals() [10]int64 {
	return [10]int64{r.mass, r.mean[0][0], int64(r.opt.mask), r.opt.cost,
		int64(r.exact.mask), r.exact.cost, int64(r.rounded.mask), r.rounded.cost,
		int64(r.scaled.mask), r.scaled.cost}
}

func (r result) record(name string) []string {
	z := []string{name}
	for _, v := range []int64{int64(r.N), int64(r.k), r.K, r.L, r.p, r.q, int64(r.N * r.N), r.mass,
		r.mean[0][0], r.den, r.bound} {
		z = append(z, strconv.FormatInt(v, 10))
	}
	for _, d := range []decision{r.opt, r.exact, r.rounded, r.scaled} {
		z = append(z, strconv.Itoa(d.mask), strconv.FormatInt(d.cost, 10))
	}
	return z
}

func named() [][]string {
	x := []term{{7, 7}, {11, 5}, {13, 6}, {14, 8}, {15, 5}}
	y := []term{{3, 8}, {5, 6}, {15, 3}}
	var out [][]string
	for _, c := range []struct {
		name string
		t    params
		x, y []term
		want [10]int64
	}{
		{"paper4", paper(4, 4), x, y,
			[10]int64{392, 12543, 15, 12543, 15, 12543, 15, 12543, 15, 12543}},
		{"paper8", paper(8, 5), []term{{3, 65}, {13, 40}, {30, 32}, {31, 4}},
			[]term{{25, 29}, {10, 42}, {23, 35}},
			[10]int64{2180, 1015144, 31, 1015144, 31, 1015144, 31, 1015144, 31, 1015144}},
		{"paper16", paper(16, 6), []term{{7, 85}, {45, 174}, {55, 90}},
			[]term{{23, 127}, {37, 140}, {63, 10}},
			[10]int64{10136, 41079320, 63, 41079320, 63, 41079320, 63, 41079320, 63, 41079320}},
		{"paper32", paper(32, 6), []term{{31, 1024}, {63, 1}}, []term{{62, 1025}, {61, 7}},
			[10]int64{65856, 2156921480, 63, 2156921480, 63, 2156921480, 63, 2156921480, 63, 2156921480}},
		// X(3) equals 16, not above it. The first exact delta is -9/2,
		// but the rounded comparison is +2. 456 exceeds 7294/16.
		{"rounded-higher", params{4, 2, 3, 8, 1, 4}, []term{{3, 16}},
			[]term{{3, 10}, {1, 8}, {2, 16}},
			[10]int64{152, 7294, 3, 358, 3, 358, 0, 456, 3, 358}},
		{"split-differs", params{4, 4, 1, 3, 1, 4}, x, y,
			[10]int64{392, 96468, 6, 227, 6, 227, 15, 303, 6, 227}},
		{"not-optimal", params{4, 3, 2, 2, 1, 4}, []term{{5, 10}, {6, 6}, {3, 4}},
			[]term{{2, 2}, {5, 4}}, [10]int64{100, 11648, 3, 160, 1, 164, 1, 164, 1, 164}},
	} {
		v := test(c.t, c.x, c.y)
		check(v.totals() == c.want, c.name)
		out = append(out, v.record(c.name))
	}
	return out
}

func regress(verbose bool) [][]string {
	var out [][]string
	var count, over, missed, early, late int
	var cmp [3]int
	var sums [6]int64
	run := func(t params, x, y []term) {
		r := test(t, x, y)
		count++
		if verbose {
			out = append(out, r.record(fmt.Sprintf("check%04d", count)))
		}
		if r.rounded.cost*r.den > r.mean[0][0] {
			over++
		}
		if r.exact.cost > r.opt.cost {
			missed++
		}
		late += pop(r.exact.mask)
		early += r.k - pop(r.exact.mask)
		switch {
		case r.rounded.cost > r.exact.cost:
			cmp[0]++
		case r.rounded.cost == r.exact.cost:
			cmp[1]++
		default:
			cmp[2]++
		}
		for i, v := range []int64{r.mass, r.bound, r.opt.cost, r.exact.cost, r.rounded.cost, r.scaled.cost} {
			sums[i] += v
		}
	}
	for x := int64(1); x <= 8; x++ {
		for y := int64(1); y <= 8; y++ {
			for a := int64(0); a <= 8; a++ {
				for b := int64(0); b <= 8; b++ {
					v := []term{{3, 2 * y}}
					if a > 0 {
						v = append(v, term{1, 2 * a})
					}
					if b > 0 {
						v = append(v, term{2, 2 * b})
					}
					run(params{4, 2, 3, 8, 1, 4}, []term{{3, 2 * x}}, v)
				}
			}
		}
	}
	// Explicit 32-bit recurrence fixes the fixtures across Go releases.
	seed := uint32(331)
	next := func(n int) int {
		seed = 1664525*seed + 1013904223
		return int((uint64(seed) * uint64(n)) >> 32)
	}
	for i := 0; i < 288; i++ {
		N, k := 8, 5
		if i >= 256 {
			N, k = 16, 6
		}
		makeSide := func(minSize int) []term {
			var masks []int
			for j := 1; j < 1<<k; j++ {
				if pop(j) > minSize {
					masks = append(masks, j)
				}
			}
			v := make([]term, 3+next(6))
			for j := range v {
				v[j].mask = masks[next(len(masks))]
				v[j].count = int64(1 + next(N*N/2))
			}
			return v
		}
		x := makeSide(N / 4)
		y := makeSide(N / 8)
		K := int64(1 + next(6))
		L := int64(1 + next(20))
		p := [8]int64{0, 1, 2, 3, 4, 6, 7, 8}[i%8]
		run(params{N, k, K, L, p, 8}, x, y)
	}
	check(count == 5472 && over == 11 && missed == 350, "regression counts")
	check(early == 4509 && late == 7331 && cmp == [3]int{174, 5291, 7}, "regression decisions")
	check(sums == [6]int64{1588108, 1673420, 2292947, 2444382, 2452928, 2444382}, "regression totals")
	fmt.Fprintf(os.Stderr, "OK: %d cases, rounded above expectation %d, exact conditional above optimum %d\n",
		count, over, missed)
	return out
}

// A nontrivial p from the paper, using symmetry rather than 2^514 entries.
// W has d=512 points, a and b are two other points, c=N^2.
// X: c copies of W+a and W+b each, one W+a+b. Y: one W+a+b.
// D(T) is false precisely when T contains both a and b. Thus
// g(S)=2^(d+1) if S meets {a,b}, zero otherwise. The two special bits
// are decided last. Every W-bit is strictly cheaper late for every fixed
// completion, and its two D branches coincide even with trial rounding.
func large() {
	const d = 512
	t := paper(4096, d+2)
	check(t.p == 3 && t.q == 4 && t.K == 1<<48 && t.L == 81, "large parameters")
	c := int64(t.N * t.N)
	penalty := new(big.Int).Lsh(big.NewInt(t.L), d+1)
	pow := func(x int64, n int) *big.Int {
		return new(big.Int).Exp(big.NewInt(x), big.NewInt(int64(n)), nil)
	}
	var sum big.Int
	var end [4]*big.Int
	for j := 0; j <= d; j++ {
		ways := new(big.Int).Binomial(d, int64(j))
		ways.Mul(ways, pow(3, j))
		for a := 0; a < 4; a++ {
			f := c*int64(4-pop(a)) + 2*power(2, 2-pop(a))
			z := new(big.Int).Mul(big.NewInt(f), big.NewInt(t.K))
			z.Lsh(z, uint(d-j))
			if a != 0 {
				z.Add(z, penalty)
			}
			if j == d {
				end[a] = z
			}
			w := new(big.Int).Mul(ways, pow(3, pop(a)))
			sum.Add(&sum, w.Mul(w, z))
		}
	}
	// E[Z]*4^(d+2), from E[f]=2*c*(5/4)^(d+1)+2*(5/4)^(d+2).
	want := new(big.Int).Mul(big.NewInt(40*c+50), big.NewInt(t.K))
	want.Mul(want, pow(5, d))
	errTerm := new(big.Int).Mul(big.NewInt(15), penalty)
	want.Add(want, errTerm.Mul(errTerm, pow(4, d)))
	check(sum.Cmp(want) == 0, "large binomial expectation")
	check(end[0].String() == "18889468183278394540032", "large optimum value")
	// By symmetry, the first special bit's conditional difference has
	// numerator z1+3*z3-z0-3*z2. K and the penalty are divisible by 4.
	diff := new(big.Int).Sub(end[3], end[2])
	diff.Mul(diff, big.NewInt(3))
	diff.Add(diff, new(big.Int).Sub(end[1], end[0]))
	check(diff.Sign() > 0 && end[2].Cmp(end[0]) > 0, "large early bits")
	check(end[1].Cmp(end[0]) > 0 && end[3].Cmp(end[0]) > 0, "large optimum")
	check(new(big.Int).Lsh(end[0], 2*(d+2)).Cmp(&sum) <= 0, "large bound")
	fmt.Fprintf(os.Stderr, "OK: N=4096 p=3/4 by symmetry, 512 late, 2 early, Z=%s\n", end[0])
}

func main() {
	verbose := len(os.Args) == 2 && os.Args[1] == "-all"
	check(len(os.Args) == 1 || verbose, "usage: go run ./tools/centercheck/conditional [-all]")
	rows := [][]string{{"case", "N", "points", "K", "L", "p_num", "p_den", "threshold",
		"M_N", "expect_num", "expect_den", "rounding_allowance",
		"opt_mask", "opt_Z", "exact_mask", "exact_Z", "rounded_mask", "rounded_Z",
		"scaled_mask", "scaled_Z"}}
	rows = append(rows, named()...)
	rows = append(rows, regress(verbose)...)
	large()
	if err := csv.NewWriter(os.Stdout).WriteAll(rows); err != nil {
		panic(err)
	}
}
