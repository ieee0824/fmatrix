package digitwork

import (
	"math/big"
	"math/bits"
	"math/rand"
	"testing"
)

// Independent scalar reference for docs/MIXED_CHECKS.md. A group has
// x-r=b*a, y-s=c*d-a, h-t=-d, with |a|<p and |d|<q after screening.
const (
	linkedGroups = 512
	linkedCols   = 1536
	linkedT      = 1 << 24
)

type linkedCase struct {
	k, b, c, p, q                                      int
	alpha                                              []int
	s, t                                               int // beta_i=s*q^i, b*alpha_i-beta_i=t*p^i mod c*s
	P, J, n, unit                                      int
	oldRows, rows, edges, plain, scaled, maxL, maxFake int
	// Chernoff parameters in 1e-8, upper bounds on normalized MGFs in 1e-6.
	lambda, bound   [2]int
	words, retryMAC int
}

var linkedCases = []linkedCase{
	{
		k: 768, b: 283, c: 189, p: 2, q: 3, s: 2, t: 275,
		alpha: []int{13, 22, 32, 28, -52, -50, 62, -146},
		P:     11, J: 3, n: 4, unit: 259, oldRows: 74, rows: 55, edges: 36,
		plain: 396, scaled: 342, maxL: 83600, maxFake: 8087102,
		lambda: [2]int{416, 424}, bound: [2]int{984059, 984030},
		words: 35334, retryMAC: 505171,
	},
	{
		k: 1024, b: 233, c: 179, p: 3, q: 4, s: 5, t: 764,
		alpha: []int{-62, 129, -143, 136, -17, 39},
		P:     7, J: 4, n: 3, unit: 1161, oldRows: 86, rows: 76, edges: 57,
		plain: 373, scaled: 204, maxL: 58816, maxFake: 5348402,
		lambda: [2]int{407, 680}, bound: [2]int{989925, 978010},
		words: 1003932, retryMAC: 5857566,
	},
	{
		k: 1152, b: 211, c: 173, p: 4, q: 5, s: 6, t: 583,
		alpha: []int{-71, -38, 40, 82, -62},
		P:     9, J: 10, n: 7, unit: 1, oldRows: 103, rows: 90, edges: 81,
		plain: 836, scaled: 836, maxL: 49826, maxFake: 4341048,
		lambda: [2]int{512, 592}, bound: [2]int{987769, 985980},
		words: 7457, retryMAC: 21013865,
	},
}

func linkedAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func linkedPow(x, n int) int64 {
	v := int64(1)
	for range n {
		v *= int64(x)
	}
	return v
}

func linkedGCD(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

func (p linkedCase) width() int { return p.J*len(p.alpha) + p.n }

type linkedPair [2]int

func (p linkedCase) inner(i int) linkedPair {
	return linkedPair{p.alpha[i], p.s * int(linkedPow(p.q, i))}
}

// Build actual coefficients of P U_j - U_{j-1} plus the two balanced
// digits of each outer pair. The tail has either fewer outer groups or
// (K=768) a single complete U without any outer group.
func (p linkedCase) build(count int) [][]linkedPair {
	g := len(p.alpha)
	h := min(p.J, (count+g-1)/g)
	rows := make([][]linkedPair, h)
	for j := range rows {
		rows[j] = make([]linkedPair, count)
		for i := range g {
			u := p.inner(i)
			rows[j][j*g+i] = linkedPair{p.P * u[0], p.P * u[1]}
			if j > 0 {
				rows[j][(j-1)*g+i] = linkedPair{-u[0], -u[1]}
			}
		}
	}
	for i := h * g; i < count; i++ {
		for d, w := range []int{p.c + p.p, p.b * p.p} {
			v := int64(p.unit*w) * linkedPow(p.p*p.q, i-h*g)
			for j := range rows {
				r := int(v % int64(p.P))
				if 2*r > p.P {
					r -= p.P
				}
				rows[j][i][d] = r
				v = (v - int64(r)) / int64(p.P)
			}
		}
	}
	return rows
}

// Verify the proof on the implemented rows, rather than enumerating a
// Cartesian product of up to 114 signed carry coordinates.
func (p linkedCase) verify(t *testing.T, rows [][]linkedPair) {
	t.Helper()
	g, h, count := len(p.alpha), len(rows), len(rows[0])
	mod := linkedPow(p.P, h)
	if count < h*g || count > h*g+p.n || mod < linkedPow(p.p*p.q, count-h*g) ||
		linkedGCD(p.unit*p.b*p.c, p.P) != 1 || linkedGCD(p.t, p.c*p.s) != 1 ||
		int64(p.c*p.s) < linkedPow(p.p, g) || p.P%2 != 1 || p.b%2 != 1 || p.c%2 != 1 {
		t.Fatalf("K=%d: insufficient capacity or nonunit", p.k)
	}
	for i := range g {
		u := p.inner(i)
		if (p.b*u[0]-u[1]-p.t*int(linkedPow(p.p, i)))%(p.c*p.s) != 0 ||
			p.c*u[1] != p.c*p.s*int(linkedPow(p.q, i)) {
			t.Fatalf("K=%d: inner congruence at %d", p.k, i)
		}
	}
	for i := range count {
		var a, d int64
		for j := h - 1; j >= 0; j-- {
			v := rows[j][i]
			if i < h*g {
				w := 0
				if i/g == j {
					w = p.P
				} else if i/g == j-1 {
					w = -1
				}
				u := p.inner(i % g)
				if v != (linkedPair{w * u[0], w * u[1]}) {
					t.Fatal("inner chain links", p.k, i, j)
				}
			} else if max(linkedAbs(v[0]), linkedAbs(v[1])) > p.P/2 {
				t.Fatal("unbalanced outer digit", p.k, i, j)
			}
			a = a*int64(p.P) + int64(p.b*v[0]-v[1])
			d = d*int64(p.P) + int64(p.c*v[1])
		}
		want := int64(0)
		if i >= h*g {
			want = int64(p.unit*p.b*p.c) * linkedPow(p.p*p.q, i-h*g)
		}
		if (a-want)%mod != 0 || (d-int64(p.p)*want)%mod != 0 {
			t.Fatalf("K=%d: weighted carry coefficients at %d", p.k, i)
		}
	}
}

func TestLinkedMixedRows(t *testing.T) {
	for _, p := range linkedCases {
		for _, unit := range []int{1, p.unit} {
			v := p
			v.unit = unit
			checks, edges, outer, peak, fake := 0, 0, 0, 0, 0
			for start := 0; start < linkedGroups; start += p.width() {
				rows := v.build(min(p.width(), linkedGroups-start))
				v.verify(t, rows)
				checks += len(rows)
				edges += len(rows) - 1
				for _, row := range rows {
					l, f := 0, 0
					for i, u := range row {
						l += linkedAbs(u[0]) + linkedAbs(u[1])
						f += linkedAbs(u[0])*(p.b/2) + linkedAbs(u[1])*(p.c/2)
						if i >= len(rows)*len(p.alpha) {
							for _, w := range u {
								if w != 0 {
									outer++
								}
							}
						}
					}
					peak, fake = max(peak, l), max(fake, f)
				}
			}
			if checks != p.rows || edges != p.edges || peak > linkedT || fake > linkedT ||
				p.k*peak >= 1<<30 || (unit == 1 && outer != p.plain) ||
				(unit == p.unit && (outer != p.scaled || peak != p.maxL || fake != p.maxFake)) {
				t.Fatalf("K=%d unit=%d rows=%d edges=%d outer=%d L=%d F=%d", p.k, unit, checks, edges, outer, peak, fake)
			}
			terms := checks*2*len(p.alpha) + outer
			t.Logf("K=%d unit=%d checks=%d dense=%d saved=%d outer=%d pack terms=%d compare terms=%d scalings=%d previous=%d",
				p.k, unit, checks, (linkedGroups+checks)*p.k*linkedCols, (p.oldRows-checks)*p.k*linkedCols,
				outer, terms*p.k, terms*linkedCols, checks*linkedCols, edges*linkedCols)
		}
	}
}

type linkedInput [][3][]int8
type linkedValue [3]int

func linkedNew(count, k int) (linkedInput, []int8) {
	a := make(linkedInput, count)
	for i := range a {
		for d := range a[i] {
			a[i][d] = make([]int8, k)
		}
	}
	return a, make([]int8, k)
}

func linkedSupport(v []int8) (int, []uint64) {
	w, m := 0, make([]uint64, len(v)/64)
	for i, x := range v {
		if x != 0 {
			w++
			m[i/64] |= uint64(1) << (i % 64)
		}
	}
	return w, m
}

func linkedGuard(left []int8, right []uint64, r, limit int) (bool, int) {
	w, mask := linkedSupport(left)
	used := 0
	for w+linkedAbs(r) >= limit && used < len(mask) {
		w -= bits.OnesCount64(mask[used] &^ right[used])
		used++
	}
	return w+linkedAbs(r) < limit, used
}

func linkedCenter(z, b int) (int, int) {
	r := z % b
	if r > b/2 {
		r -= b
	} else if r < -b/2 {
		r += b
	}
	return r, (z - r) / b
}

func linkedObserve(left []int, right []int8) (int, bool) {
	w := 0
	var z float32
	for k, x := range left {
		w += linkedAbs(x)
		z += float32(x) * float32(right[k])
	}
	return int(z), w+linkedAbs(int(z)) <= 2*linkedT
}

// Production can cache both masks and the row budgets. Here each trial
// is one output column in a disjoint block. The oracle below is separate
// from both the float32 paths and the local integer repair.
type linkedPath struct {
	primary, support, auxiliary, unequal bool
	words, direct                        int
}

func (p linkedCase) trial(t *testing.T, a linkedInput, b []int8) linkedPath {
	t.Helper()
	var path linkedPath
	rows := p.build(len(a))
	g := len(p.alpha)
	_, mb := linkedSupport(b)
	packed := make([]int, p.k)
	got := make([]linkedValue, len(a))
	for i, triple := range a {
		for k := range packed {
			packed[k] = int(triple[0][k]) + p.b*(int(triple[1][k])+p.c*int(triple[2][k]))
		}
		z, ok := linkedObserve(packed, b)
		if !ok {
			path.primary = true
			continue
		}
		x, q := linkedCenter(z, p.b)
		y, h := linkedCenter(q, p.c)
		got[i] = linkedValue{x, y, h}
		for d, limit := range []int{p.p * p.b, p.q*p.c - p.p + 1} {
			pass, n := linkedGuard(triple[d], mb, got[i][d], limit)
			path.words += n
			if !pass {
				path.support = true
			}
		}
	}
	previous := 0
	for j, row := range rows {
		// Assemble the measured row from the actual trits, with all
		// contributions combined before taking its absolute row sum.
		clear(packed)
		for i, u := range row {
			for d, c := range u {
				if c == 0 {
					continue
				}
				for k, x := range a[i][d] {
					packed[k] += c * int(x)
				}
			}
		}
		value, ok := linkedObserve(packed, b)
		if !ok {
			path.auxiliary = true
		}
		// Predict the result by reusing each U exactly once.
		current := 0
		for i := range g {
			u, r := p.inner(i), got[j*g+i]
			current += u[0]*r[0] + u[1]*r[1]
		}
		predicted := p.P*current - previous
		previous = current
		for i := len(rows) * g; i < len(a); i++ {
			for d, c := range row[i] {
				if c != 0 {
					predicted += c * got[i][d]
				}
			}
		}
		if predicted != value {
			path.unequal = true
		}
	}
	if path.primary || path.support || path.auxiliary || path.unequal {
		clear(got)
		for i, triple := range a {
			for d, x := range triple {
				for k, y := range b {
					got[i][d] += int(x[k]) * int(y)
					path.direct++
				}
			}
		}
	}
	for i, triple := range a {
		var want linkedValue
		for k, y := range b {
			for d, x := range triple {
				want[d] += int(x[k]) * int(y)
			}
		}
		if got[i] != want {
			t.Fatalf("K=%d group=%d got %v want %v path=%+v", p.k, i, got[i], want, path)
		}
	}
	return path
}

func TestLinkedMixedProducts(t *testing.T) {
	rng := rand.New(rand.NewSource(283189))
	fill := func(v []int8) {
		for i := range v {
			v[i] = int8(rng.Intn(3) - 1)
		}
	}
	for _, p := range linkedCases {
		for _, count := range []int{p.width(), linkedGroups % p.width()} {
			a, b := linkedNew(count, p.k)
			for range 4 {
				for _, triple := range a {
					for _, v := range triple {
						fill(v)
					}
				}
				fill(b)
				p.trial(t, a, b)
			}
			for k := range b {
				b[k] = 1
			}
			reset := func() {
				for _, triple := range a {
					for _, v := range triple {
						clear(v)
					}
				}
			}
			put := func(i, d, x int) {
				for k := 0; k < linkedAbs(x); k++ {
					a[i][d][k] = 1
					if x < 0 {
						a[i][d][k] = -1
					}
				}
			}
			retry := 3 * count * p.k
			reset()
			for i := range a {
				for d := range a[i] {
					put(i, d, (1-2*((i+d)%2))*(i+1+d))
				}
			}
			if r := p.trial(t, a, b); r.direct != 0 {
				t.Fatal("exact nonzero path", p.k, r)
			}
			for _, sign := range []int{-1, 1} {
				// Errors in both the first and last group must be detected,
				// including the special one-row tail and a short outer part.
				for _, i := range []int{0, count - 1} {
					reset()
					put(i, 0, sign*p.b)
					r := p.trial(t, a, b)
					if !r.unequal || r.primary || r.auxiliary || r.support || r.direct != retry {
						t.Fatal("missed carry", p.k, i, r)
					}
				}
				// d0=q, d1=-1. Every comparison agrees, yet the
				// support bound fails and integer repair is essential.
				reset()
				put(0, 1, sign*p.q*p.c)
				put(1, 1, -sign*p.c)
				r := p.trial(t, a, b)
				if r.unequal || !r.support || r.primary || r.auxiliary || r.direct != retry {
					t.Fatal("invisible unchecked pair", p.k, r)
				}
			}
			reset()
			put(0, 2, p.k)
			if r := p.trial(t, a, b); !r.primary || r.direct != retry {
				t.Fatal("main budget", p.k, r)
			}
			reset()
			for k := range b {
				a[len(p.alpha)-1][1][k] = int8(1 - 2*(k%2))
				b[k] = 0
			}
			if r := p.trial(t, a, b); !r.auxiliary || r.primary || r.support || r.unequal || r.direct != retry {
				t.Fatal("auxiliary budget", p.k, r)
			}
			// At equality a word must be inspected. Its first bit
			// alone suffices here. The all-zero right column is exact.
			reset()
			put(0, 0, p.b*p.p)
			if r := p.trial(t, a, b); r.words != 1 || r.direct != 0 {
				t.Fatal("one word", p.k, r)
			}
		}
	}
}

func TestLinkedMixedBoundaries(t *testing.T) {
	for _, p := range linkedCases {
		for _, d := range []struct{ base, radix, slack int }{{p.b, p.p, 0}, {p.c, p.q, p.p - 1}} {
			limit := d.base*d.radix - d.slack
			for a := -d.slack; a <= d.slack; a++ {
				for x := -p.k; x <= p.k; x++ {
					r, v := linkedCenter(x+a, d.base)
					if r+v*d.base != x+a || linkedAbs(r) > d.base/2 ||
						(linkedAbs(x)+linkedAbs(r) < limit && linkedAbs(v) >= d.radix) {
						t.Fatal("invalid carry bound", p.k, x, a, d)
					}
				}
			}
			left, right := make([]int8, p.k), make([]int8, p.k)
			for i := range limit {
				left[i], right[i] = 1, 1
			}
			_, mb := linkedSupport(right)
			ok, n := linkedGuard(left, mb, 0, limit)
			_, v := linkedCenter(limit+d.slack, d.base)
			if ok || n != p.k/64 || v != d.radix {
				t.Fatal("strict boundary", p.k, d)
			}
		}
	}
	// Observe the predicate at 2T and 2T+1, including a real roundoff.
	for _, sign := range []int{-1, 1} {
		b := []int8{1, 1, 1}
		if z, ok := linkedObserve([]int{sign * linkedT, 0, -sign * (linkedT - 2)}, b); !ok || z != 2*sign {
			t.Fatal("rejected equality")
		}
		if z, ok := linkedObserve([]int{sign * linkedT, sign, -sign * (linkedT - 2)}, b); ok || z != 2*sign {
			t.Fatal("accepted rounded observation")
		}
	}
}

func linkedBigPow(v, n int) *big.Int {
	return new(big.Int).Exp(big.NewInt(int64(v)), big.NewInt(int64(n)), nil)
}

// Return two upper tails of F=A^(k-j) B^j with denominator 9^k.
// Equating coefficients in (AB)F'=((k-j)A'B+jAB')F needs just the
// preceding four coefficients, even when j changes by 64 each time.
func linkedTails(k, j int, a, b [3]int, cut [2]int) (out [2]big.Int) {
	var q, r [5]int
	for x, u := range a {
		for y, v := range b {
			q[x+y] += u * v
			r[x+y] += u * v * ((k-j)*x + j*y)
		}
	}
	var ring [5]big.Int
	ring[0].Mul(linkedBigPow(a[0], k-j), linkedBigPow(b[0], j))
	var w big.Int
	for n := 0; n <= 2*k; n++ {
		g := &ring[n%5]
		if n > 0 {
			g.SetInt64(0)
			for i := 1; i <= min(n, 4); i++ {
				w.SetInt64(int64(r[i] - (n-i)*q[i]))
				w.Mul(&w, &ring[(n-i)%5])
				g.Add(g, &w)
			}
			g.Quo(g, w.SetInt64(int64(n*q[0])))
		}
		for i, c := range cut {
			if n >= c {
				out[i].Add(&out[i], g)
			}
		}
	}
	return
}

// Count the exact number of trit assignments at every signed row
// coefficient. At most 32 independent trits, so 3^32 fits int64.
func linkedHistogram(coeff []int) []int64 {
	h := []int64{1}
	for _, v := range coeff {
		c := linkedAbs(v)
		next := make([]int64, len(h)+2*c)
		for i, w := range h {
			next[i] += w
			next[i+c] += w
			next[i+2*c] += w
		}
		h = next
	}
	return h
}

// Check the advertised Chernoff constants with rational arithmetic.
// For 0<=x<=1, S_12(x)<=exp(x)<=S_12(x)+3/13!<S_12(x)+1e-9.
// The numerator averages exp(lambda*z) for z=0,|v|,2|v|.
func (p linkedCase) chernoff(t *testing.T, kind int) *big.Rat {
	t.Helper()
	coeff := []int{1, p.b, p.b * p.c}
	extra := 0
	if kind == 1 {
		coeff = nil
		for i := range p.alpha {
			for _, v := range p.inner(i) {
				coeff = append(coeff, p.P*v, -v)
			}
		}
		extra = (p.P - 1) * p.n
	}
	h := linkedHistogram(coeff)
	half := len(h) / 2
	const scale = 100000000
	theta := p.lambda[kind]
	goal := 2*linkedT + 1 - 2*p.k*extra
	if 2*half*theta > scale || goal <= 0 || int64(goal)*int64(theta) > int64(p.k)*scale {
		t.Fatal("Taylor range", p.k, kind)
	}
	var moments [13]big.Int
	var weight, z big.Int
	for i, n := range h {
		if n == 0 {
			continue
		}
		weight.SetInt64(n)
		z.SetInt64(int64(linkedAbs(i - half)))
		for r := range moments {
			moments[r].Add(&moments[r], &weight)
			weight.Mul(&weight, &z)
		}
	}
	count := linkedPow(3, len(coeff))
	if moments[0].Int64() != count {
		t.Fatal("trit histogram", p.k, kind)
	}
	upper, lower := big.NewRat(1, 1), big.NewRat(1, 1)
	u, v := big.NewRat(1, 1), big.NewRat(1, 1)
	for r := 1; r < len(moments); r++ {
		u.Mul(u, big.NewRat(int64(theta), int64(scale*r)))
		v.Mul(v, big.NewRat(int64(theta)*int64(goal), int64(scale)*int64(p.k*r)))
		term := new(big.Rat).SetFrac(&moments[r], big.NewInt(3*count))
		term.Mul(term, big.NewRat(1+1<<r, 1))
		upper.Add(upper, term.Mul(term, u))
		lower.Add(lower, v)
	}
	upper.Add(upper, big.NewRat(1, 1000000000))
	const norm = 1000000
	if upper.Quo(upper, lower).Cmp(big.NewRat(int64(p.bound[kind]), norm)) > 0 {
		t.Fatalf("K=%d kind=%d excessive MGF %s", p.k, kind, upper.FloatString(12))
	}
	num := linkedBigPow(p.bound[kind], p.k)
	return new(big.Rat).SetFrac(num.Lsh(num, 1), linkedBigPow(norm, p.k))
}

func linkedCeil(x *big.Rat) int {
	var q, r big.Int
	q.QuoRem(x.Num(), x.Denom(), &r)
	if r.Sign() > 0 {
		q.Add(&q, big.NewInt(1))
	}
	return int(q.Int64())
}

func TestLinkedMixedExpectedWork(t *testing.T) {
	for _, p := range linkedCases {
		const cells = linkedGroups * linkedCols
		den := linkedBigPow(9, p.k)
		x, a, b := [3]int{2, 5, 2}, [3]int{5, 2, 2}, [3]int{7, 0, 2}
		// Here x encodes 1+X, so an absolute tail starts above k+b/2.
		digit := linkedTails(p.k, 0, x, x, [2]int{p.k + p.b/2 + 1, p.k + p.c/2 + 1})
		var words, fail big.Int
		limits := [2]int{p.p * p.b, p.q*p.c - (p.p - 1)}
		for j := 0; j < p.k; j += 64 {
			tails := linkedTails(p.k, j, a, b, limits)
			for i := range tails {
				n := tails[i].Lsh(&tails[i], 1)
				if n.Cmp(den) > 0 {
					n = den
				}
				words.Add(&words, n)
			}
		}
		// On a low carry the middle representative can change. For
		// probes charge every word, for final failure allow |a|<=p-1.
		words.Add(&words, new(big.Int).Mul(&digit[0], big.NewInt(int64(2*(p.k/64)))))
		words.Mul(&words, big.NewInt(cells))
		expectedWords := new(big.Rat).SetFrac(&words, den)
		limits[1] -= p.p - 1
		unsupported := linkedTails(p.k, p.k, a, b, limits)
		for i := range digit {
			fail.Add(&fail, &digit[i])
			fail.Add(&fail, &unsupported[i])
		}
		fail.Mul(&fail, big.NewInt(2*cells))
		retry := new(big.Rat).SetFrac(&fail, den)
		main, aux := p.chernoff(t, 0), p.chernoff(t, 1)
		main.Mul(main, big.NewRat(cells, 1))
		aux.Mul(aux, big.NewRat(int64(p.rows*linkedCols), 1))
		retry.Add(retry, main).Add(retry, aux)
		work := new(big.Rat).Mul(retry, big.NewRat(int64(3*p.width()*p.k), 1))
		if linkedCeil(expectedWords) != p.words || linkedCeil(work) != p.retryMAC {
			t.Fatalf("K=%d expected words <=%s retry MAC <=%s", p.k, expectedWords.FloatString(6), work.FloatString(6))
		}
		t.Logf("K=%d expected upper bounds words=%s main rejects=%s auxiliary rejects=%s blocks=%s direct MAC=%s",
			p.k, expectedWords.FloatString(6), main.FloatString(8), aux.FloatString(8), retry.FloatString(6), work.FloatString(6))
	}
}
