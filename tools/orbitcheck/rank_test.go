package main

import (
	"math/big"
	"slices"
	"testing"
)

func brInts(values ...int64) brVec {
	row := make(brVec, len(values))
	for j, x := range values {
		row[j] = big.NewInt(x)
	}
	return row
}

func brSame(a, b brVec) bool {
	return slices.EqualFunc(a, b, func(x, y *big.Int) bool { return x.Cmp(y) == 0 })
}

// The plan has no access to the matrix, its generation labels or the clean part.
func brCheckProduct(t *testing.T, d brRows, p brPlan, terms int) {
	t.Helper()
	n := len(d[0])
	count := len(p.b[0])*(n+len(p.coord)) + len(p.shared) + len(p.cell)
	if count != terms {
		t.Fatalf("structural count %d want %d", count, terms)
	}
	for j := 0; j <= n; j++ {
		x := brZero(n)
		if j < n {
			x[j].SetInt64(1)
		} else {
			for k, v := range x {
				v.Lsh(big.NewInt(int64(k-n/2)), 80)
				v.Add(v, big.NewInt(int64(k*k+7)))
			}
		}
		y, got := p.mul(x)
		if got != terms || len(y) != len(d) {
			t.Fatalf("actual terms %d want %d, output rows %d want %d", got, terms, len(y), len(d))
		}
		for i, row := range d {
			var want *big.Int
			if j < n {
				want = row[j]
			} else {
				want = brDot(row, x)
			}
			if y[i].Cmp(want) != 0 {
				t.Fatalf("input %d row %d: got %s want %s", j, i, y[i], want)
			}
		}
	}
}

func brGrid() (data, clean brRows) {
	const n = 250
	for i := range n {
		row, z := brZero(n), brZero(n)
		x, y := i%5, (i/5)%5
		for j := range n {
			v := 2 * (j + 1) * (1 + x*(j%5) + y*((j/5)%5))
			z[j].SetInt64(int64(v))
			if i%25 == (j+1)%25 {
				v += 2
			}
			if i == j {
				v++
			}
			row[j].SetInt64(int64(v))
		}
		data = append(data, row)
		clean = append(clean, z)
	}
	return data, clean
}

func TestRankGrid250(t *testing.T) {
	d, clean := brGrid()
	f := brInfer(d, -1, false)
	if !slices.Equal(f.pivot, []int{0, 1, 5}) || f.den.Cmp(big.NewInt(6)) != 0 {
		t.Fatalf("pivots %v, denominator %s", f.pivot, f.den)
	}
	known := brInfer(d, 11, true)
	if known.tried != 0 || !slices.Equal(known.pivot, f.pivot) || known.den.Cmp(f.den) != 0 {
		t.Fatalf("known cap gave pivots %v, denominator %s, trials %d", known.pivot, known.den, known.tried)
	}
	for j := range f.num {
		if !brSame(known.num[j], f.num[j]) {
			t.Fatalf("known cap gave a different relation at %d", j)
		}
	}
	p, c := brBuild(d, f, 1, true)
	if c.invalid != 12 || c.maxTerms != 2 || len(p.coord) != 25 || len(p.shared) != 250 || len(p.cell) != 250 {
		t.Fatalf("stats %+v, groups %d, shared %d, cells %d", c, len(p.coord), len(p.shared), len(p.cell))
	}
	if !brSame(brVec{c.h[0][0], c.h[1][1], c.h[2][2]}, brInts(6, 3, 1)) {
		t.Fatalf("unexpected Hermite basis %v", c.h)
	}
	// Verify the clean part separately, so a flexible residual cannot hide an error.
	for i, row := range clean {
		base := brSelect(row, f.pivot)
		for j, x := range row {
			if brDot(p.coord[p.group[i]], p.b[j]).Cmp(x) != 0 ||
				brDot(base, f.num[j]).Cmp(new(big.Int).Mul(x, f.den)) != 0 {
				t.Fatalf("incorrect common part at %d,%d", i, j)
			}
			if (d[i][j].Bit(0) != 0) != (i == j) {
				t.Fatalf("unexpected parity at %d,%d", i, j)
			}
		}
	}
	brCheckProduct(t, d, p, 1325)
	raw, rawCheck := brBuild(d, f, 1, false)
	if rawCheck.maxTerms != 8 || len(raw.coord) != 27 {
		t.Fatalf("one-sided check %+v, groups %d", rawCheck, len(raw.coord))
	}
	brCheckProduct(t, d, raw, 2665)

	// The two certificates here use only d, f and p.
	r := len(f.pivot)
	selected := make(brRows, r)
	for i, j := range f.pivot {
		selected[i] = p.b[j]
	}
	if brDet(selected).Sign() == 0 {
		t.Fatal("selected basis is singular")
	}
	for j, col := range p.b {
		for k, b := range col {
			var z, a big.Int
			for i := range r {
				z.Add(&z, a.Mul(selected[i][k], f.num[j][i]))
			}
			if z.Cmp(a.Mul(f.den, b)) != 0 {
				t.Fatalf("candidate relation fails for column %d coordinate %d", j, k)
			}
		}
	}
	delta, tried := p.distance()
	u0 := c.radius
	if f.full != 82 || f.maxMiss != 43 || u0 != 11 || delta != 200 || tried != 300 {
		t.Fatalf("packing=%d relation radius=%d radius=%d distance=%d trials=%d", f.full, f.maxMiss, u0, delta, tried)
	}
	rankCap, coefCap := (delta-1)/r-u0, (delta-1)/(r+1)-u0
	if (f.full-1)/r != 27 || rankCap != 55 || coefCap != 38 {
		t.Fatalf("rank bound %d, coefficient bound %d", rankCap, coefCap)
	}
	// Minimize the lower bound over every possible rank of a dense two-factor control.
	lower := len(d) * len(d)
	for a := 0; a <= len(d); a++ {
		lower = min(lower, 2*len(d)*a+100*max(0, 25-r-a)-len(d))
	}
	if lower != 1950 {
		t.Fatalf("control lower bound %d", lower)
	}
	t.Logf("n=250 rank=%d groups=%d terms=1325 one-sided=2665 dense=62500 control_lower=%d radius=%d rank_cap=%d relation_cap=%d", r, len(p.coord), lower, u0, rankCap, coefCap)
}

func TestRankIndependentPermutations(t *testing.T) {
	d, _ := brGrid()
	a := make(brRows, len(d))
	for i := range a {
		row := d[(31*i+7)%len(d)]
		for j := range row {
			a[i] = append(a[i], row[(17*j+3)%len(d)])
		}
	}
	f := brInfer(a, -1, false)
	p, c := brBuild(a, f, 1, true)
	if !slices.Equal(f.pivot, []int{0, 1, 2}) || f.den.Cmp(big.NewInt(1596)) != 0 || c.radius != 11 {
		t.Fatalf("pivots %v denominator %s radius %d", f.pivot, f.den, c.radius)
	}
	brCheckProduct(t, a, p, 1325)
}

func TestRankSharp(t *testing.T) {
	for _, m := range []int{10, 11} {
		a := make(brRows, m)
		for i := range a {
			a[i] = brInts(1, int64(i), int64(i+1))
		}
		for j := range 3 {
			a[3*j][j].Add(a[3*j][j], big.NewInt(1))
		}
		fast, sharp := brInfer(a, 1, false), brInfer(a, 1, true)
		if !slices.Equal(sharp.pivot, []int{0, 1}) || !brSame(sharp.num[2], brInts(1, 1)) || sharp.den.Cmp(big.NewInt(1)) != 0 {
			t.Fatalf("m=%d pivots %v coefficients %v/%s", m, sharp.pivot, sharp.num[2], sharp.den)
		}
		if m == 10 && (len(fast.pivot) != 3 || fast.full != 3 || sharp.tried != 10) {
			t.Fatalf("m=10 expected fast failure and 10 trials, got rank %d packing %d trials %d", len(fast.pivot), fast.full, sharp.tried)
		}
		if m == 11 && (len(fast.pivot) != 2 || sharp.tried != 0) {
			t.Fatalf("m=11 rank %d trials %d", len(fast.pivot), sharp.tried)
		}
	}
}

func TestRankBoundaries(t *testing.T) {
	// A column radius of one allows two different ranks at delta=2*r*u.
	a := brRows{brInts(1, 1), brInts(1, 2), brInts(1, 3), brInts(1, 4), brInts(1, 5)}
	b := brRows{brInts(1, 1), brInts(2, 2), brInts(3, 3), brInts(1, 1), brInts(1, 1)}
	d := brRows{a[0], b[1], a[2], b[3], a[4]}
	closeTo := func(obs, candidate brRows) {
		t.Helper()
		for j := range obs[0] {
			total := 0
			for i := range obs {
				if obs[i][j].Cmp(candidate[i][j]) != 0 {
					total++
				}
			}
			if total != 1 {
				t.Fatalf("column %d radius %d", j, total)
			}
		}
	}
	closeTo(d, a)
	closeTo(d, b)
	for i := range a {
		if b[i][0].Sign() == 0 || b[i][0].Cmp(b[i][1]) != 0 {
			t.Fatal("b should have rank one")
		}
		for j := range i {
			if brDet(brRows{a[i], a[j]}).Sign() == 0 {
				t.Fatal("a should have rank two and minimum support four")
			}
		}
	}
	// Both ranks equal one, yet the coefficients differ at delta=2*(r+1)*u.
	x := brRows{brInts(3, 6), brInts(3, 6), brInts(3, 6), brInts(3, 6)}
	y := brRows{brInts(2, 6), brInts(2, 6), brInts(3, 9), brInts(3, 9)}
	o := brRows{y[0], x[1], y[2], x[3]}
	closeTo(o, x)
	closeTo(o, y)
	for i := range x {
		if x[i][0].Sign() == 0 || y[i][0].Sign() == 0 ||
			brDot(x[i], brInts(2, -1)).Sign() != 0 || brDot(y[i], brInts(3, -1)).Sign() != 0 {
			t.Fatal("different rank-one relations must both be feasible")
		}
	}
	// Two distinct rank-two planes at the sharp coefficient boundary.
	left := brRows{brInts(-2, 1, -1)}
	right := brRows{left[0]}
	mid := brRows{left[0]}
	for i := int64(1); i <= 6; i++ {
		v := brInts(6*i, 6, 6*i+6)
		z := slices.Clone(v)
		switch (i - 1) / 2 {
		case 0:
			z[0] = big.NewInt(3*i - 6)
		case 1:
			z[1] = big.NewInt(2 - 2*i)
		case 2:
			z[2] = big.NewInt(12*i + 18)
		}
		left, right = append(left, v), append(right, z)
		if i%2 == 0 {
			mid = append(mid, v)
		} else {
			mid = append(mid, z)
		}
	}
	closeTo(mid, left)
	closeTo(mid, right)
	for index, rows := range []brRows{left, right} {
		normal := []brVec{brInts(1, 1, -1), brInts(2, 3, -1)}[index]
		if brSupport(rows, normal) != 0 {
			t.Fatal("plane relation failed")
		}
		for i, a := range rows {
			for _, b := range rows[:i] {
				if brDet(brRows{a[:2], b[:2]}).Sign() == 0 {
					t.Fatal("expected every pair to have rank two")
				}
			}
		}
	}
}

func TestRankZeroAndEvenDenominator(t *testing.T) {
	a := brRows{brInts(0, 0), brInts(0, 0), brInts(0, 0), brInts(0, -7)}
	f := brInfer(a, 1, true)
	if len(f.pivot) != 0 {
		t.Fatalf("rank-zero case gave %v", f.pivot)
	}
	p, _ := brBuild(a, f, 1, true)
	brCheckProduct(t, a, p, 1)
	v := brRows{brInts(2, 1), brInts(4, 2), brInts(6, 3), brInts(8, 4), brInts(5, 5)}
	f = brInfer(v, 1, false)
	p, c := brBuild(v, f, 1, true)
	if !slices.Equal(f.pivot, []int{0}) || f.den.Cmp(big.NewInt(2)) != 0 || c.invalid != 1 {
		t.Fatalf("even denominator pivots=%v d=%s invalid=%d", f.pivot, f.den, c.invalid)
	}
	brCheckProduct(t, v, p, 9)
}

// A literal packing uses Gram determinants for independence and explicitly
// stores every partial basis. This tests prefix multiplicities independently.
func TestRankCompactPacking(t *testing.T) {
	var seed uint32 = 91
	next := func() int {
		seed = 1664525*seed + 1013904223
		return int(seed >> 2)
	}
	for q := 1; q <= 4; q++ {
		vect := func() brVec {
			w := brZero(q)
			for _, x := range w {
				x.SetInt64(int64(next()%5 - 2))
			}
			return w
		}
		for trial := range 30 {
			rows := make(brRows, 1+next()%22)
			literal := make([][]brRows, q)
			full := 0
			for i := range rows {
				v := vect()
				rows[i] = v
				for d := q - 1; d >= 0; d-- {
					var pack brRows
					if d != 0 {
						if len(literal[d]) == 0 {
							continue
						}
						pack = literal[d][len(literal[d])-1]
					}
					candidate := append(pack, v)
					gram := make(brRows, d+1)
					for s, a := range candidate {
						for _, b := range candidate {
							gram[s] = append(gram[s], brDot(a, b))
						}
					}
					if brDet(gram).Sign() == 0 {
						continue
					}
					if d != 0 {
						literal[d] = literal[d][:len(literal[d])-1]
					}
					if d+1 == q {
						full++
					} else {
						literal[d+1] = append(literal[d+1], candidate)
					}
					break
				}
			}
			c := brStrip(rows, 0)
			if c.full != full {
				t.Fatalf("q=%d trial=%d packing=%d want %d", q, trial, c.full, full)
			}
			for d, packs := range literal {
				if c.left[d] != len(packs) {
					t.Fatalf("q=%d trial=%d level %d has %d packets want %d", q, trial, d, c.left[d], len(packs))
				}
				for _, pack := range packs {
					if c.normal != nil && brSupport(pack, c.normal) != 0 {
						t.Fatal("residual normal is invalid")
					}
				}
			}
			h := 1 + next()%6
			kept := brStrip(rows, h).kept
			if len(kept) > q*h {
				t.Fatal("short list over cap")
			}
			for range 24 {
				w := vect()
				u, v := brSupport(rows, w), brSupport(kept, w)
				if v < min(u, h) || v > u {
					t.Fatalf("cap=%d original=%d kept=%d", h, u, v)
				}
			}
		}
	}
}

// A true zero column, an intermediate dependent column and errors wider than
// 64 bits. Altering a pivot group aliases its coordinates with a neighbor.
func TestRankRectangular(t *testing.T) {
	for _, tc := range []struct {
		r, m, h, den, one, two int
	}{
		{3, 128, 4, 420, 444, 297},
		{4, 192, 3, 840, 677, 497},
	} {
		r, m, h := tc.r, tc.m, tc.h
		b := brRows{
			brInts(0, 0, 0, 0), brInts(6, 0, 0, 0), brInts(18, 0, 0, 0),
			brInts(1, 10, 0, 0), brInts(3, 0, 14, 0), brInts(2, 0, 0, 8),
		}[:r+2]
		for j := range b {
			b[j] = b[j][:r]
		}
		for j := len(b); j < 41; j++ {
			col := brZero(r)
			col[0].SetInt64(int64(23 + j))
			for k := 1; k < r; k++ {
				col[k].SetInt64(int64((j*j+13*j*k+7*k)%17 - 7))
			}
			b = append(b, col)
		}
		data := make(brRows, m)
		for i := range data {
			label := ((29*i + 11) % m) / h
			z := brInts(1, int64(label%8), int64(label/8))
			if r == 4 {
				z = brInts(1, int64(label%4), int64((label/4)%4), int64(label/16))
			}
			for j, col := range b {
				x := brDot(z, col)
				if j == 3 && label == 1 {
					x.Sub(x, big.NewInt(10))
				}
				if j >= r+2 && label == (13*j+9)%(m/h) {
					x.Add(x, big.NewInt(int64(10000+j)))
				}
				if (29*i+11)%m == (17*j+65)%m {
					x.Add(x, new(big.Int).Lsh(big.NewInt(1), 78))
					x.Add(x, big.NewInt(int64(103*j+5)))
				}
				data[i] = append(data[i], x)
			}
		}
		f := brInfer(data, -1, false)
		if !slices.Equal(f.pivot, []int{1, 3, 4, 5}[:r]) || f.den.Cmp(big.NewInt(int64(tc.den))) != 0 {
			t.Fatalf("r=%d pivots=%v denominator=%s", r, f.pivot, f.den)
		}
		one, _ := brBuild(data, f, 1, false)
		two, c := brBuild(data, f, 1, true)
		if len(two.coord) != m/h || c.radius != h+1 || c.maxTerms != 2 {
			t.Fatalf("r=%d groups=%d radius=%d max terms=%d", r, len(two.coord), c.radius, c.maxTerms)
		}
		brCheckProduct(t, data, one, tc.one)
		brCheckProduct(t, data, two, tc.two)
	}
}
