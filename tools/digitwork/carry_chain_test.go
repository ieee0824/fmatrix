package digitwork

import (
	"math/big"
	"testing"
)

// Independent of the implementation used for timing. A group contributes
// x-r = b*a, y-s = b*c-a, h-t = -c to each linear check.
type chainProofCoeff [3]int

func (u chainProofCoeff) effect(b int) (int, int) {
	return b*u[0] - u[1], b*u[1] - u[2]
}

func chainProofAbs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

func chainProofZ(x int) *big.Int { return big.NewInt(int64(x)) }

func chainProofPower(x, n int) *big.Int {
	return new(big.Int).Exp(chainProofZ(x), chainProofZ(n), nil)
}

func TestCarryChainIntegerBounds(t *testing.T) {
	// The 512 groups have 1024 independently variable carry coordinates.
	// Check both capacity conventions without floating-point logarithms.
	for _, tc := range []struct{ k, b, w, need int }{
		{512, 179, 3, 86},
		{640, 161, 4, 99},
		{768, 147, 5, 111},
		{1024, 127, 8, 136},
	} {
		k, b, w := tc.k, tc.b, tc.w
		fits := func(d int) bool { return k*(1+d+d*d) <= (1<<24)-512 }
		if !fits(b) || fits(b+2) || (k+b/2-4)/(b+1) != w {
			t.Fatalf("K=%d: invalid b=%d or w=%d", k, b, w)
		}
		box := chainProofPower(w+1, 1024)
		for _, limit := range []int{(1 << 24) / k, ((1 << 24) - 1) / (k - 1)} {
			width := 1 + w*(b+1)*limit
			if chainProofPower(width, tc.need-1).Cmp(box) >= 0 ||
				chainProofPower(width, tc.need).Cmp(box) < 0 {
				t.Fatalf("K=%d L=%d width=%d: wrong minimum %d", k, limit, width, tc.need)
			}
			t.Logf("K=%d L=%d width=%d minimum=%d", k, limit, width, tc.need)
		}
	}
}

// A proper, independent component would have to satisfy the capacity
// inequalities both inside the component and in the remaining rows.
// Here all three input rows of each product stay in one component.
func TestCarryChainComponent640(t *testing.T) {
	const width = 1 + 4*162*((1<<24)/640)
	var found [][2]int
	for rows := 1; rows < 99; rows++ {
		a, b := chainProofPower(width, rows), chainProofPower(width, 99-rows)
		for triples := 1; triples < 512; triples++ {
			if chainProofPower(25, triples).Cmp(a) <= 0 && chainProofPower(25, 512-triples).Cmp(b) <= 0 {
				found = append(found, [2]int{rows, triples})
			}
		}
	}
	if len(found) != 2 || found[0] != [2]int{35, 181} || found[1] != [2]int{64, 331} {
		t.Fatal(found)
	}
}

type chainProofInner struct {
	b int
	u chainProofCoeff
}

type chainProofPlan struct {
	k, m, outerBase int
	inner           []chainProofInner
	radix           []int
	// 'h' and 'y' use the same outer groups but disjoint inner groups.
	// 'p' interleaves the two outer coordinates in one chain.
	roles                        string
	outer, copies, tailSize      int
	wantRows, wantPeak, wantFake int
}

func chainProofMain(t *testing.T, k, m, b int) {
	t.Helper()
	r := b/2 + 4
	a := (k + r) / b
	c := (k + r + a) / b
	if b < 65 || b > 255 || b%2 == 0 || k*(1+b+b*b) > (1<<24)-512 || a >= m || c >= m {
		t.Fatalf("K=%d b=%d m=%d: invalid main row, carry bounds (%d,%d)", k, b, m, a, c)
	}
}

// A collision in [0,m-1]^(2g) is exactly a nonzero kernel vector in
// [1-m,m-1]^(2g). Reflecting a coordinate makes its weight positive
// without changing injectivity. Enumerate this small box only once per U.
func chainProofCheckInner(t *testing.T, p chainProofPlan) {
	t.Helper()
	var weights []int
	width, count := 1, 1
	for _, in := range p.inner {
		chainProofMain(t, p.k, p.m, in.b)
		a, c := in.u.effect(in.b)
		for _, w := range []int{a, c} {
			weights = append(weights, chainProofAbs(w))
			width += (p.m - 1) * chainProofAbs(w)
			count *= p.m
		}
	}
	seen := make([]bool, width)
	visits := 0
	var visit func(int, int)
	visit = func(pos, value int) {
		if pos == len(weights) {
			if seen[value] {
				t.Fatalf("K=%d: collision in inner check at %d", p.k, value)
			}
			seen[value] = true
			visits++
			return
		}
		for d := 0; d < p.m; d++ {
			visit(pos+1, value+d*weights[pos])
		}
	}
	visit(0, 0)
	if visits != count {
		t.Fatalf("K=%d: checked %d of %d inner states", p.k, visits, count)
	}
}

// Expand v starting at position start, retaining the residue modulo the
// product of the remaining radices. At a tie use the negative remainder.
// sign is applied after expansion, in particular for the delayed -U.
func chainProofPlace(rows [][]chainProofCoeff, radix []int, start, group, digit, sign int, v *big.Int) {
	q := new(big.Int).Set(v)
	for j := start; j < len(rows) && q.Sign() != 0; j++ {
		p := chainProofZ(radix[j])
		r := new(big.Int).Mod(q, p)
		if 2*int(r.Int64()) >= radix[j] {
			r.Sub(r, p)
		}
		rows[j][group][digit] += sign * int(r.Int64())
		q.Sub(q, r).Quo(q, p)
	}
}

func chainProofBuild(p chainProofPlan, role rune) ([][]chainProofCoeff, []int) {
	n := len(p.inner) * len(p.radix)
	bases := make([]int, n+p.outer)
	rows := make([][]chainProofCoeff, len(p.radix))
	for j := range rows {
		rows[j] = make([]chainProofCoeff, len(bases))
	}
	for j, radix := range p.radix {
		for i, in := range p.inner {
			group := j*len(p.inner) + i
			bases[group] = in.b
			for d, u := range in.u {
				rows[j][group][d] = radix * u
				if p.k == 640 {
					if j+1 < len(rows) {
						rows[j+1][group][d] = -u
					}
				} else {
					chainProofPlace(rows, p.radix, j+1, group, d, -1, chainProofZ(u))
				}
			}
		}
	}
	for i := 0; i < p.outer; i++ {
		bases[n+i] = p.outerBase
		switch role {
		case 'h':
			chainProofPlace(rows, p.radix, 0, n+i, 2, 1, chainProofPower(p.m, i))
		case 'y':
			chainProofPlace(rows, p.radix, 0, n+i, 1, 1, chainProofPower(p.m, i))
		case 'p':
			q := chainProofPower(6, 2*i)
			chainProofPlace(rows, p.radix, 0, n+i, 0, 1, new(big.Int).Mul(chainProofZ(151), q))
			chainProofPlace(rows, p.radix, 0, n+i, 1, 1, new(big.Int).Mul(chainProofZ(145*6), q))
		}
	}
	return rows, bases
}

// Check the weighted sum of the actual integer rows, one carry coordinate
// at a time. The two-chain case first determines every c from the h chain,
// then every a from the y chain. Interleaving instead uses a common unit b².
func chainProofVerify(t *testing.T, p chainProofPlan, role rune, rows [][]chainProofCoeff, bases []int) {
	t.Helper()
	n := len(bases) - p.outer
	mod := big.NewInt(1)
	for _, radix := range p.radix {
		mod.Mul(mod, chainProofZ(radix))
	}
	digits := p.outer
	if role == 'p' {
		digits *= 2
		if new(big.Int).GCD(nil, nil, mod, chainProofZ(p.outerBase*p.outerBase)).Cmp(big.NewInt(1)) != 0 {
			t.Fatal("outer multiplier is not invertible")
		}
	}
	if mod.Cmp(chainProofPower(p.m, digits)) < 0 {
		t.Fatalf("K=%d: insufficient outer capacity", p.k)
	}
	for g, b := range bases {
		var a, c big.Int
		for j := len(rows) - 1; j >= 0; j-- {
			u := rows[j][g]
			// Once the outer errors vanish, induction from j=0 leaves
			// exactly radix[j]*U on the previously unchecked groups.
			if g < n && g/len(p.inner) >= j {
				var want chainProofCoeff
				if g/len(p.inner) == j {
					for d, v := range p.inner[g%len(p.inner)].u {
						want[d] = p.radix[j] * v
					}
				}
				if u != want {
					t.Fatalf("K=%d: invalid triangular entry (%d,%d)", p.k, j, g)
				}
			}
			da, dc := u.effect(b)
			a.Mul(&a, chainProofZ(p.radix[j])).Add(&a, chainProofZ(da))
			c.Mul(&c, chainProofZ(p.radix[j])).Add(&c, chainProofZ(dc))
		}
		var wantA, wantC big.Int
		if g >= n {
			q := chainProofPower(p.m, g-n)
			switch role {
			case 'h':
				wantC.Neg(q)
			case 'y':
				wantA.Neg(q)
				wantC.Mul(q, chainProofZ(b))
			case 'p':
				wantA.Mul(q, q).Mul(&wantA, chainProofZ(b*b))
				wantC.Mul(&wantA, chainProofZ(p.m))
			default:
				t.Fatal("unknown chain role")
			}
		}
		a.Sub(&a, &wantA).Mod(&a, mod)
		c.Sub(&c, &wantC).Mod(&c, mod)
		if a.Sign() != 0 || c.Sign() != 0 {
			t.Fatalf("K=%d role=%c group=%d: nonzero coefficient residual (%s,%s)", p.k, role, g, &a, &c)
		}
	}
}

// The 640 tail uses four ordinary five-group checks. For 512 this is
// the whole construction, including the short final group.
func chainProofTail(t *testing.T, p chainProofPlan, groups int) ([]chainProofCoeff, []int) {
	t.Helper()
	b := p.outerBase
	power := 1
	for i := 0; i < groups; i++ {
		power *= p.m
	}
	u := (power - 1 + b - 1) / b
	coeff := b*u + 1
	if coeff < power || coeff%b != 1 {
		t.Fatal("invalid carry multiplier")
	}
	row := make([]chainProofCoeff, groups)
	bases := make([]int, groups)
	q := 1
	for i := range row {
		row[i] = chainProofCoeff{-u * q, q, 0}
		bases[i] = b
		a, c := row[i].effect(b)
		if a != -coeff*q || c != b*q {
			t.Fatal("invalid ordinary carry identity")
		}
		q *= p.m
	}
	return row, bases
}

func chainProofRun(t *testing.T, p chainProofPlan) {
	t.Helper()
	chainProofMain(t, p.k, p.m, p.outerBase)
	peak, fakePeak := 0, 0
	checkBounds := func(row []chainProofCoeff, bases []int) {
		l, fake := 0, 0
		for i, u := range row {
			low := chainProofAbs(u[0]) + chainProofAbs(u[1])
			top := chainProofAbs(u[2])
			l += low + top
			fake += (bases[i]/2+4)*low + (p.k+p.m-1)*top
		}
		if p.k*l > 1<<24 || fake > 1<<24 {
			t.Fatalf("K=%d L=%d: actual bound %d, provisional bound %d", p.k, l, p.k*l, fake)
		}
		peak = max(peak, l)
		fakePeak = max(fakePeak, fake)
	}
	groups, checks := 0, 0
	if p.copies > 0 {
		chainProofCheckInner(t, p)
		if p.roles != "hy" && p.roles != "p" {
			t.Fatal("incomplete set of outer checks")
		}
		// Copies are disjoint translations of this same block.
		for _, role := range p.roles {
			rows, bases := chainProofBuild(p, role)
			chainProofVerify(t, p, role, rows, bases)
			for _, row := range rows {
				checkBounds(row, bases)
			}
			checks += len(rows) * p.copies
			groups += (len(bases) - p.outer) * p.copies
		}
		groups += p.outer * p.copies
	}
	for groups < 512 {
		if p.tailSize < 1 {
			t.Fatalf("K=%d: missing %d groups", p.k, 512-groups)
		}
		row, bases := chainProofTail(t, p, min(p.tailSize, 512-groups))
		checkBounds(row, bases)
		groups += len(row)
		checks++
	}
	if groups != 512 || checks != p.wantRows || peak != p.wantPeak || fakePeak != p.wantFake {
		t.Fatalf("K=%d: groups=%d rows=%d peak=%d provisional=%d", p.k, groups, checks, peak, fakePeak)
	}
	t.Logf("K=%d groups=%d checks=%d total=%d peak L=%d actual=%d provisional=%d",
		p.k, groups, checks, groups+checks, peak, p.k*peak, fakePeak)
}

func TestCarryChainFiniteLayouts(t *testing.T) {
	t.Run("K512", func(t *testing.T) {
		chainProofRun(t, chainProofPlan{
			k: 512, m: 4, outerBase: 179, tailSize: 6,
			wantRows: 86, wantPeak: 32760, wantFake: 3046680,
		})
	})
	t.Run("K640", func(t *testing.T) {
		chainProofRun(t, chainProofPlan{
			k: 640, m: 5, outerBase: 161,
			inner: []chainProofInner{
				{161, chainProofCoeff{97, -8, 0}},
				{149, chainProofCoeff{-1, 21, 4}},
				{155, chainProofCoeff{504, -5, 0}},
				{159, chainProofCoeff{4, 11, -1}},
			},
			radix: []int{38, 38, 38, 38}, roles: "hy", outer: 9, copies: 12, tailSize: 5,
			wantRows: 100, wantPeak: 25639, wantFake: 2228390,
		})
	})
	t.Run("K768", func(t *testing.T) {
		radix := make([]int, 111)
		for i := range radix {
			radix[i] = 9
		}
		chainProofRun(t, chainProofPlan{
			k: 768, m: 6, outerBase: 145,
			inner: []chainProofInner{
				{145, chainProofCoeff{1, 9, 0}},
				{145, chainProofCoeff{-3, 54, 0}},
				{145, chainProofCoeff{0, 324, 0}},
				{145, chainProofCoeff{0, 1944, 0}},
			},
			radix: radix, roles: "p", outer: 68, copies: 1,
			wantRows: 111, wantPeak: 21170, wantFake: 1608920,
		})
	})
	t.Run("K1024", func(t *testing.T) {
		radix := make([]int, 17)
		for i := range radix {
			radix[i] = 29
		}
		radix[2], radix[3], radix[5] = 28, 28, 28
		chainProofRun(t, chainProofPlan{
			k: 1024, m: 9, outerBase: 127,
			inner: []chainProofInner{
				{127, chainProofCoeff{0, 23, 5}},
				{127, chainProofCoeff{-2, 7, -2}},
				{127, chainProofCoeff{-48, 465, 6}},
			},
			radix: radix, roles: "hy", outer: 26, copies: 4,
			wantRows: 136, wantPeak: 16369, wantFake: 1615893,
		})
	})
}
