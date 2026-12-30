package main

import (
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/matrixcases"
)

func pathCheck(t *testing.T, a []int64, m, k int) *pathPlan {
	t.Helper()
	raw := slices.Clone(a)
	p := compilePath(raw, m, k)
	if p == nil || !slices.Equal(a, raw) {
		t.Fatal("invalid compilation")
	}
	clear(raw) // The plan owns the residual and both recovery chains.
	nz := 0
	for _, v := range a {
		if v != 0 {
			nz++
		}
	}
	mul, add := p.Operations()
	if mul+add > 2*nz || mul != len(p.value)+len(p.patch) || p.RetainedBytes() == 0 {
		t.Fatalf("budget %dx%d operands %d cost (%d,%d)", m, k, nz, mul, add)
	}
	g := rand.New(rand.NewPCG(9931, 129))
	for _, n := range []int{1, 4, 7} {
		x := make([]int64, k*n)
		for j := range x {
			x[j] = int64(g.Uint64())
		}
		x[0] = -1 << 63
		saved := slices.Clone(x)
		want := matrixcases.Product(a, x, m, k, n)
		y := make([]int64, m*n)
		for j, v := range want {
			y[j] = ^v
		}
		w := make([]int64, p.WorkLen(n))
		for j := range w {
			w[j] = -23
		}
		before := slices.Clone(y)
		if err := p.Mul(y, x, n, w[:len(w)-1]); err != pathErrWork || !slices.Equal(y, before) {
			t.Fatal("short work")
		}
		if err := p.Mul(y[1:], x, n, w); err != pathErrShape || !slices.Equal(y, before) {
			t.Fatal("short output")
		}
		if err := p.Mul(y, x, n, w); err != nil || !slices.Equal(y, want) || !slices.Equal(x, saved) {
			t.Fatalf("product %d x %d width %d: %v", m, k, n, err)
		}
		for _, offset := range []int{0, 1} {
			buf := make([]int64, max(len(x), len(y)+offset))
			copy(buf, x)
			dst := buf[offset:][:len(y)]
			if err := p.Mul(dst, buf[:len(x)], n, w); err != nil || !slices.Equal(dst, want) {
				t.Fatalf("overlap %d x %d width %d offset %d", m, k, n, offset)
			}
		}
	}
	return p
}

// Reference counts from an independent exact integer reconstruction.
// Neither the labels nor the affine basis are passed to compilePath.
func TestPathGrid(t *testing.T) {
	for _, tc := range []struct{ q, clean, edited int }{
		{4, 290, 345}, {8, 1246, 1486}, {12, 2838, 3448}, {16, 5118, 5912},
	} {
		for _, edit := range []bool{false, true} {
			a, _, _ := matrixcases.BasisGrid(tc.q, edit)
			d := tc.q * tc.q
			p := pathCheck(t, a, d, d)
			want := tc.clean
			if edit {
				want = tc.edited
			}
			mul, add := p.Operations()
			if mul+add != want {
				t.Fatalf("q %d edited %v got %d + %d want %d", tc.q, edit, mul, add, want)
			}
		}
	}
}

func TestPathRectangular(t *testing.T) {
	const m, k = 48, 31
	a := make([]int64, m*k)
	for r := range m {
		i := (7*r + 11) % m
		for c := range k {
			j := (5*c + 2) % k
			v := int64(5000 + i*2048 + 17*j + (i/4+1)*j*j)
			if (i%2 == 1) != (j%3 == 2) {
				v = -v
			}
			if i == (3*j+7)%m {
				v = 1 - v
			}
			a[r*k+c] = v
		}
	}
	p := pathCheck(t, a, m, k)
	mul, add := p.Operations()
	if mul != 135 || add != 222 || len(p.patch) != 30 {
		t.Fatal("missing mixed recovery", mul, add, len(p.patch))
	}
	for _, n := range []int{1, 4} {
		x, y, w := make([]int64, k*n), make([]int64, m*n), make([]int64, p.WorkLen(n))
		for j := range x {
			x[j] = int64(j - 13)
		}
		if got := testing.AllocsPerRun(20, func() {
			if err := p.Mul(y, x, n, w); err != nil {
				panic(err)
			}
		}); got != 0 {
			t.Fatalf("width %d allocations %g", n, got)
		}
	}
}

func TestPathAdverse(t *testing.T) {
	// A majority ranks 0 before 1, 1 before 2, and 2 before 0.
	a := []int64{1, 2, 3, 3, 1, 2, 2, 3, 1}
	v := pathAxis{a, 3, 3, 1, 3}
	if !v.before(0, 1) || !v.before(1, 2) || !v.before(2, 0) {
		t.Fatal("expected cycle")
	}
	pathCheck(t, a, 3, 3)
	// An ordered rank-one rectangle with no zero first or second
	// differences. A rank factorization wins, but our paths cannot.
	const m, k = 14, 17
	a = make([]int64, m*k)
	for i := range m {
		for j := range k {
			a[i*k+j] = int64((i + 1) * (i + 1) * (j + 1) * (j + 1))
		}
	}
	p := pathCheck(t, a, m, k)
	mul, add := p.Operations()
	if mul != m*k || add != m*k || p.end != nil {
		t.Fatal("expected dense fallback")
	}
	clear(a)
	p = pathCheck(t, a, m, k)
	mul, add = p.Operations()
	if mul+add != 0 {
		t.Fatal("nonzero price for zero matrix")
	}
}

func TestPathArbitrary(t *testing.T) {
	var nilPlan *pathPlan
	if compilePath(nil, 0, 2) != nil || compilePath([]int64{1}, 2, 2) != nil ||
		compilePath(nil, pathLimit, 2) != nil || nilPlan.WorkLen(1) != 0 ||
		nilPlan.Mul(nil, nil, 1, nil) != pathErrShape {
		t.Fatal("invalid shape")
	}
	g := rand.New(rand.NewPCG(4910, 92))
	pool := [...]int64{-1 << 63, 1<<63 - 1, 1 << 62, 3, -3, 1, -1, 0, 0, 0}
	for iter := range 120 {
		m, k := 1+g.IntN(21), 1+g.IntN(23)
		if iter%5 == 0 {
			m = 1
		}
		if iter%7 == 0 {
			k = 1
		}
		a := make([]int64, m*k)
		for i := range a {
			a[i] = pool[g.IntN(len(pool))]
			if iter%3 == 0 {
				a[i] = int64(g.Uint64())
			}
		}
		p := pathCheck(t, a, m, k)
		if p.WorkLen(0) != 0 || p.WorkLen(pathLimit+1) != 0 {
			t.Fatal("invalid width")
		}
	}
}

func TestPathNonunitPatch(t *testing.T) {
	// The middle coefficient -2 of a second difference annihilates
	// MinInt64. The four unit-weight observations still determine it.
	const d = 5
	const value int64 = -1 << 63
	steps := pathChain(pathIdentity(d), []bool{true, false, true, true, false}, nil, 2)
	data := make([]int64, d*d)
	data[d+1] = value
	pathRows(data, d, steps)
	for i := range d {
		pathDifference(data[i*d:][:d], steps)
	}
	nz := 0
	for _, v := range data {
		if v != 0 {
			nz++
		}
	}
	fix := pathExtract(data, d, d, steps, steps)
	if nz != 4 || len(fix) != 1 || fix[0] != (pathFix{1, 1, value}) {
		t.Fatal("nonunit footprint", nz, len(fix))
	}
	for _, v := range data {
		if v != 0 {
			t.Fatal("residual from a pure pulse")
		}
	}
}

func TestPathFootprints(t *testing.T) {
	for n := 1; n <= 8; n++ {
		order := pathIdentity(n)
		slices.Reverse(order)
		for mask := 0; mask < 1<<(n-1); mask++ {
			heads, sign := make([]bool, n), make([]bool, n)
			heads[0] = true
			for j := 1; j < n; j++ {
				heads[j] = mask&(1<<(j-1)) != 0
				sign[j] = j%3 != 0
			}
			for degree := 1; degree <= 2; degree++ {
				ops := pathChain(order, sign, heads, degree)
				span := pathSpans(n, ops)
				for i, s := range span {
					x := make([]int64, n)
					x[i] = 1
					pathDifference(x, ops)
					want := make([]int64, n)
					for t := 0; t < s.size; t++ {
						want[s.at[t]] = int64(s.scale[t])
					}
					if s.size > 4 || !slices.Equal(want, x) {
						t.Fatal("footprint", n, mask, i)
					}
					pathApply(x, 1, ops)
					clear(want)
					want[i] = 1
					if !slices.Equal(want, x) {
						t.Fatal("inverse", n, mask, i)
					}
				}
			}
		}
	}
}
