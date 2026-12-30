package main

import (
	"bytes"
	"encoding/csv"
	"math/big"
	"math/bits"
	"slices"
	"strings"
	"testing"
)

func checkAll(t *testing.T, a matrix, p *plan, x []int64, basis bool) audit {
	t.Helper()
	report, err := verify(a, p, p.compile(false), p.compile(true), []query{{x, denseExact(a, x)}}, basis)
	if err != nil {
		t.Fatal(err)
	}
	if report.checked != int64(a.rows) || basis && report.basis != int64(len(a.cells)) {
		t.Fatal("not every output was checked", report)
	}
	return report
}

func TestSixRows(t *testing.T) {
	a := matrix{6, 6, []int64{
		7770, 7116, 2812, 1631, -4440, -3410,
		3345, 3564, 1036, 743, -1785, -1634,
		12210, 10668, 4588, 2516, -7104, -5180,
		1125, 1788, 154, 299, -453, -746,
		5565, 5340, 1924, 1187, -3108, -2522,
		9990, 8892, 3700, 2072, -5772, -4298,
	}}
	x := []int64{2, -1, 3, 0, 2, 1}
	want := []int64{4570, 1030, 8128, -728, 2824, 6346}
	for _, method := range []string{"pairs", "five", "all"} {
		p, _, err := prepare(a, 1, 0, method)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(p.order, []int{1, 5, 3, 0, 4, 2}) || p.jumps != 5 || p.extras != 0 {
			t.Fatal(method, p.order, p.jumps, p.extras)
		}
		for i, c := range []int64{4, -2, 1, 5, -3, 2} {
			if p.scale[i] != signed(c) {
				t.Fatal(method, "scale", i, p.scale[i])
			}
		}
		got := p.exact(x)
		for i, v := range want {
			if got[i].Cmp(big.NewInt(v)) != 0 {
				t.Fatal(method, i, &got[i], v)
			}
		}
		if p.compile(false).ops != (work{add: 20, mul: 23}) || p.compile(true).ops != (work{add: 20, mul: 17}) {
			t.Fatal("unexpected counts", p.compile(false).ops, p.compile(true).ops)
		}
		checkAll(t, a, p, x, true)
	}
}

// Independent BigInt (JavaScript) fixtures and exact operation counts.
func TestRectailRegression(t *testing.T) {
	for _, f := range []struct {
		n, e, jumps, extra, ops int
		family, sum             string
	}{
		{24, 0, 64, 0, 269, "scrambled", "-4129354020"},
		{48, 0, 138, 0, 561, "scrambled", "-602194814225"},
		{96, 0, 283, 0, 1139, "scrambled", "-10470451521077"},
		{24, 1, 94, 0, 329, "scrambled", "-3543780688"},
		{48, 2, 292, 47, 963, "scrambled", "-793322961857"},
		{96, 3, 778, 180, 2489, "scrambled", "-11704759570057"},
		{96, 0, 283, 0, 1139, "sidon", "2560117532826931763805"},
	} {
		c := config{n: f.n, d: 3, damage: f.e, rhs: 1, seed: 43, family: f.family}
		a, err := sample(c)
		if err != nil {
			t.Fatal(err)
		}
		x := queries(a, c)[0].x
		for _, method := range []string{"pairs", "five", "all"} {
			p, _, err := prepare(a, c.d, c.damage, method)
			if err != nil {
				t.Fatal(c, method, err)
			}
			o := p.compile(false).ops
			if p.jumps != f.jumps || p.extras != f.extra || o.add+o.mul != int64(f.ops) {
				t.Fatal(c, method, p.jumps, p.extras, o)
			}
			v := checkAll(t, a, p, x, c.n <= 48)
			if v.sum != f.sum || c.family == "sidon" && v.outsideInt64 == 0 {
				t.Fatal(c, method, v)
			}
		}
	}
}

func TestRectangular(t *testing.T) {
	for _, shape := range [][2]int{{10, 13}, {17, 8}} {
		m, n := shape[0], shape[1]
		a := matrix{m, n, make([]int64, m*n)}
		for i := range m {
			for j := range n {
				k := (j + 3) % n
				value := 100000 * int64(1+n*i+k)
				if i <= k {
					value += 3
				}
				if i%2 == 1 {
					value = -value
				}
				a.cells[i*n+j] = value * int64(5*(1+k))
			}
		}
		for _, method := range []string{"pairs", "five", "all"} {
			p, _, err := prepare(a, 1, 0, method)
			if err != nil || p.jumps != min(m, n)-1 || p.extras != 0 {
				t.Fatal(shape, method, err)
			}
			checkAll(t, a, p, make([]int64, n), true)
		}
	}
}

func TestExtremeArithmetic(t *testing.T) {
	const lo, hi int64 = -1 << 63, 1<<63 - 1
	scales := []scalar{signed(-1), signed(1), signed(-1), signed(lo), withSign(1<<63, false), signed(3), signed(-7)}
	for _, v := range []int64{lo, lo + 1, -17, -1, 0, 1, 9, hi} {
		for _, c := range scales {
			q, r := divide(v, c)
			var a, b, wantQ, wantR, got big.Int
			wantQ.QuoRem(a.SetInt64(v), c.asInt(&b), &wantR)
			if q.asInt(&got).Cmp(&wantQ) != 0 || r.asInt(&got).Cmp(&wantR) != 0 {
				t.Fatal("division", v, c, q, r)
			}
		}
	}
	a := matrix{4, 7, []int64{
		lo, lo, lo, lo, lo, lo, hi,
		hi, hi, -1, 0, hi, hi, lo,
		0, 0, 0, 0, 0, 0, 0,
		1, 0, 0, 0, 0, -1, 1,
	}}
	p, err := tailPlan(a, identity(7), scales, &prep{})
	if err != nil {
		t.Fatal(err)
	}
	checkAll(t, a, p, []int64{lo, hi, -1, 0, 1, -11, 55}, true)
	p.terms[0].c = signed(0)
	if err := p.certify(a); err == nil {
		t.Error("mutated coefficient escaped certificate")
	}
}

func TestModeTies(t *testing.T) {
	v := []scalar{{1, 0}, {-1, 0}, signed(-1), signed(1), {-1, 0}, {1, 0}, signed(-1), signed(1)}
	if got := modal(v, make([]scalar, len(v)), make([]scalar, len(v)), &prep{}); got != (scalar{-1, 0}) {
		t.Fatalf("got %+v", got)
	}
}

func TestPlaneLocations(t *testing.T) {
	for d := 0; d <= 2; d++ {
		m := 4*d + 2
		rows := make([]point, m)
		for mask := 0; mask < 1<<m; mask++ {
			if bits.OnesCount(uint(mask)) > 2*d {
				continue
			}
			for i := range m {
				x := int64(i + 1)
				rows[i] = point{3 * (x + 5), -2 * (x + 8), 7 * (x + 11)}
				if mask&(1<<i) != 0 {
					rows[i][2] += x*x + 1
				}
			}
			for _, linear := range []bool{false, true} {
				v := fitPlane(rows, linear, &prep{})
				if v == nil || !onPlane(v, point{3, 0, -7}, &prep{}) || !onPlane(v, point{0, -2, 14}, &prep{}) {
					t.Fatal("wrong plane", d, mask, linear)
				}
			}
		}
	}
}

func TestBadInputs(t *testing.T) {
	a := matrix{5, 3, []int64{24, 30, 36, 24, 36, 48, 24, 48, 72, 24, 72, 144, 24, 96, 216}}
	if _, _, err := prepare(a, 1, 0, "pairs"); err == nil {
		t.Error("ambiguous five-row input accepted under a six-row promise")
	}
	if _, _, err := prepare(matrix{6, 3, make([]int64, 18)}, 1, 0, "five"); err == nil {
		t.Error("zero denominator accepted")
	}
	if _, err := tailPlan(a, []int{0, 0, 1}, []scalar{signed(1), signed(1), signed(1)}, &prep{}); err == nil {
		t.Error("duplicate column")
	}
	if _, err := tailPlan(a, identity(3), make([]scalar, 3), &prep{}); err == nil {
		t.Error("zero multiplier")
	}
	if _, err := sample(config{n: 192, d: 3, family: "sidon"}); err == nil {
		t.Error("generator should reject out-of-range cells")
	}
}

func TestAllComparisons(t *testing.T) {
	c := config{n: 24, d: 3, seed: 43, rhs: 3, family: "scrambled"}
	var b bytes.Buffer
	methods := strings.Split(defaults, ",")
	if err := run(&b, c, methods, true); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&b).ReadAll()
	if err != nil || len(rows) != len(methods)+1 {
		t.Fatal(err, len(rows))
	}
	want := map[string]string{"ordered": "528", "sign": "528", "column": "383", "row-column": "383", "pairs": "64", "five": "64", "all": "64"}
	for _, r := range rows[1:] {
		get := func(k string) string { return r[slices.Index(rows[0], k)] }
		if get("checked") != "72" || get("basis_checked") != "576" || get("certified") != "576" {
			t.Fatal(r)
		}
		if exp, ok := want[get("method")]; ok && get("jumps") != exp {
			t.Fatal(r)
		}
		if get("method") == "pairs" && (get("shared_mul") != "128" || get("plane_dots") != "434" || get("inline_scratch") != "31") {
			t.Fatal(r)
		}
	}
}
