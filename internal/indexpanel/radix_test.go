//go:build !armprobe

package indexpanel

import (
	"encoding/csv"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// Reconstruct each row directly from its digit values, never using a
// work table. A row is only adjusted at the recorded cell coordinates.
func radixAudit(t *testing.T, p *RadixPlan, x []int8) {
	t.Helper()
	if !p.Encoded() {
		return
	}
	k, m := p.k, p.m
	data := p.data[3:]
	type vector [128]int8
	read := func() vector {
		var v vector
		for _, id := range data[1 : 1+int(data[0])] {
			j := id & 127
			if int(j) >= k || v[j] != 0 {
				t.Fatal("invalid literal")
			}
			v[j] = 1 - int8(id>>7)*2
		}
		data = data[1+int(data[0]):]
		return v
	}
	base := read()
	var factors [][]vector
	var used [128]int
	have := false
	for u := 1; u < m; {
		r := int(data[0]) + 256*int(data[1])
		if r <= 1 || m%(r*u) != 0 {
			t.Fatal("invalid digit")
		}
		data = data[2:]
		f := make([]vector, r)
		for i := range f {
			f[i] = read()
			for j, v := range f[i] {
				if v != 0 {
					if used[j] != 0 && used[j] != 1+len(factors) {
						t.Fatal("multiple digits")
					}
					used[j] = 1 + len(factors)
				}
			}
		}
		factors = append(factors, f)
		u *= r
		have = have || u == p.Span() && u < m
	}
	if n, e := p.Profile(); !have || n != len(factors) || e*3 != len(data) {
		t.Fatal("profile")
	}
	for r := range m {
		a, u := base, r
		for _, f := range factors {
			d := f[u%len(f)]
			u /= len(f)
			for j := range k {
				a[j] += d[j]
			}
		}
		for j := range k {
			if a[j] < 0 || a[j] > 1 {
				t.Fatal("nonbinary prediction")
			}
			if a[j] != x[r*k+j] {
				if len(data) < 3 || int(data[0])+256*int(data[1]) != r || int(data[2]&127) != j ||
					a[j]+1-2*int8(data[2]>>7) != x[r*k+j] {
					t.Fatal("correction", r, j)
				}
				data = data[3:]
			}
		}
	}
	if len(data) != 0 {
		t.Fatal("extra patches")
	}
}

func TestRadixBound(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 176))
	shapes := []int{4, 6, 8, 9, 12, 16, 18, 20, 30, 32, 36, 48, 60, 72, 80, 96, 108, 120, 128, 144, 180, 216, 240}
	for trial := range 460 {
		m := shapes[trial%len(shapes)]
		k := 1 + rng.IntN(10)
		if trial%40 == 0 {
			k = 128
		}
		x := make([]int8, m*k)
		for j := range k {
			stride := 1 + rng.IntN(m/3)
			digit := 2 + rng.IntN(8)
			mask := rng.Uint32()
			for i := range m {
				v := int8(mask >> (i / stride % digit) & 1)
				if rng.IntN(16) < trial%9 {
					v ^= 1
				}
				x[i*k+j] = v
			}
		}
		e0 := m * k
		for _, c := range []int{3, 11} {
			g := newRadixGraph(m, k, c)
			z := g.solve(x, 1<<28, true)
			full := g.solve(x, 1<<28, false)
			if z.q == 0 || z.cost != full.cost || z.q != full.q || z.cost.errors > e0 {
				t.Fatal(trial, c, z, full)
			}
			e0 = z.cost.errors
			if g.solve(x, z.cost.units, true).q != 0 || g.solve(x, z.cost.units+1, true).cost != z.cost {
				t.Fatal("fallback", trial, c)
			}
			a, _, _ := axisInput(x, m, k, c)
			if v := a.solve(1<<28, false); z.cost.units > 4+v.score {
				t.Fatal("lost two-digit candidate", trial, c)
			}
			for _, mode := range []RadixMode{RadixMin, RadixPlain, RadixGo} {
				p := &RadixPlan{m: m, k: k, data: g.encode(x, z, mode)}
				radixAudit(t, p, x)
				expectColumnProduct(t, p, m, k, p.data, x)
			}
			p := &AxisPlan{m: m, k: k, data: a.encode(x, a.solve(1<<28, true), AxisMin)}
			expectColumnProduct(t, (*FastAxisPlan)(p), m, k, p.data, x)
		}
	}
}

func TestRadixEdgeCases(t *testing.T) {
	x := make([]int8, 40)
	x[0], x[1], x[20], x[21] = 1, 1, 1, 1
	for i, c := range []int{3, 11} {
		a := newRadixGraph(20, 2, c)
		z := a.solve(x, 1<<28, true)
		if z.q != []int{4, 10}[i] || z.cost != ([]radixBill{{101, 4}, {118, 0}})[i] {
			t.Fatal(z)
		}
	}
	var y []int8
	for i := range 18 {
		y = append(y, int8("111100100"[i%9]-'0'), int8(1-i%2))
	}
	if z := newRadixGraph(18, 2, 3).solve(y, 1<<28, true); z.cost.units != 106 {
		t.Fatal("loose bound", z)
	}
	for _, m := range []int{1, 4, 17, 256, 32768, 65534, 65535} {
		k := 2
		if m == 256 {
			k = 128
		}
		x := make([]int8, m*k)
		for i := range x {
			if m == 256 || i%k == 0 && i/k%2 == 0 {
				x[i] = 1
			}
		}
		if m > 1 {
			x[len(x)-1] ^= 1
		}
		p, e := PackRadix(x, m, k, RadixMin)
		if e != nil {
			t.Fatal(e)
		}
		radixAudit(t, p, x)
		expectColumnProduct(t, p, m, k, p.data, x)
		if p.Mul4(nil, nil, nil) != ErrShape {
			t.Fatal("mul shape")
		}
	}
	for _, test := range []struct {
		x    []int8
		m, k int
		mode RadixMode
	}{
		{nil, 1, 1, RadixMin}, {nil, 0, 1, RadixMin}, {nil, 65536, 1, RadixMin},
		{nil, 1, 129, RadixMin}, {nil, 1, 0, RadixMin}, {[]int8{-1}, 1, 1, RadixMin},
		{[]int8{2}, 1, 1, RadixWork}, {[]int8{1}, 1, 1, 0}, {[]int8{1}, 1, 1, 5},
	} {
		if _, e := PackRadix(test.x, test.m, test.k, test.mode); e != ErrShape {
			t.Fatal("shape", test)
		}
	}
}

func TestRadixOracle(t *testing.T) {
	path := os.Getenv("FMATRIX_RADIX_ORACLE")
	if path == "" {
		t.Skip("optional independent Python comparison")
	}
	f, e := os.Open(path)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	rows, e := csv.NewReader(f).ReadAll()
	if e != nil || len(rows) != 129 {
		t.Fatal("incomplete", e)
	}
	dst, e := os.Create(os.Getenv("FMATRIX_RADIX_STATS"))
	if e != nil {
		t.Fatal(e)
	}
	w := csv.NewWriter(dst)
	if e = w.Write([]string{"case", "mode", "radices"}); e != nil {
		t.Fatal(e)
	}
	for _, r := range rows[1:] {
		v := func(i int) int {
			n, e := strconv.Atoi(r[i])
			if e != nil {
				t.Fatal(e)
			}
			return n
		}
		raw, e := os.ReadFile(filepath.Join(os.Getenv("FMATRIX_RADIX_INPUTS"), r[0]+".pmm1"))
		if e != nil {
			t.Fatal(e)
		}
		m, k, mode := v(1), v(2), RadixMode(v(3))
		x := make([]int8, m*k)
		for i := range x {
			x[i] = int8(raw[64+i])
		}
		p, e := PackRadix(x, m, k, mode)
		if e != nil {
			t.Fatal(e)
		}
		_, err := p.Profile()
		if p.Encoded() != (v(4) == 1) || p.Bytes() != v(5) || 4*p.WorkLen4() != v(6) || err != v(7) || p.Span() != v(8) {
			t.Fatal("oracle mismatch", r, p.Bytes(), p.WorkLen4()*4, err, p.Span())
		}
		radixAudit(t, p, x)
		expectColumnProduct(t, p, m, k, p.data, x)
		radices := "-"
		if p.Encoded() {
			d := p.data[4+int(p.data[3]):]
			radices = ""
			for u := 1; u < m; {
				width := int(d[0]) + 256*int(d[1])
				if u != 1 {
					radices += "x"
				}
				radices += strconv.Itoa(width)
				d = d[2:]
				for range width {
					d = d[1+int(d[0]):]
				}
				u *= width
			}
		}
		if e = w.Write([]string{r[0], r[3], radices}); e != nil {
			t.Fatal(e)
		}
		if mode == RadixMin {
			for _, other := range []RadixMode{RadixGo, RadixPlain} {
				y, e := PackRadix(x, m, k, other)
				if e != nil || p.Encoded() != y.Encoded() || p.Encoded() && !slices.Equal(p.data[1:], y.data[1:]) {
					t.Fatal("different encoding")
				}
				expectColumnProduct(t, y, m, k, y.data, x)
			}
		}
	}
	w.Flush()
	if e := w.Error(); e != nil {
		t.Fatal(e)
	}
	if e := dst.Close(); e != nil {
		t.Fatal(e)
	}
	t.Log("verified independent radix profiles", len(rows)-1)
}

// PROJECT section 7: both two-axis splits spend one fewer repair by storing
// a large irregular function. Allowing a third digit wins overall.
func TestRadixProjectedCounterexample(t *testing.T) {
	const prime, half = 13, 6
	const m = prime * prime * prime
	x := make([]int8, m)
	for i := range m {
		u, v, w := i/(prime*prime), i/prime%prime, i%prime
		if v < half || v == half && (u == 0 && w <= half || w == 0 && u <= half) {
			x[i] = 1
		}
	}
	a, err := PackAxis(x, m, 1, AxisMin)
	if err != nil {
		t.Fatal(err)
	}
	if a.Bytes() != 301 || a.Corrections() != 12 || 4*a.WorkLen4() != 1456 {
		t.Fatal("two-axis irregularity", a.Bytes(), a.Corrections(), 4*a.WorkLen4())
	}
	// The paper omits the four common bytes. In the joint format,
	// storing a two-stage predictor adds two radix fields to AxisPlan.
	g := newRadixGraph(m, 1, 3)
	g.prices(x)
	for id := g.nodes[0].start; id < g.nodes[0].stop; id++ {
		v := g.nodes[g.edges[id].to]
		second := v.stop - 1
		if g.nodes[g.edges[second].to].at != m {
			t.Fatal("missing last stage")
		}
		c := radixChoice{q: v.at, n: 2, edges: [16]int{id, second}, cost: radixBill{1761, 12}}
		z := &RadixPlan{m: m, k: 1, data: g.encode(x, c, RadixMin)}
		radixAudit(t, z, x)
		if z.Bytes() != 305 || 4*z.WorkLen4() != 1456 {
			t.Fatal("projected bytes", v.at, z.Bytes())
		}
	}
	p, err := PackRadix(x, m, 1, RadixMin)
	if err != nil {
		t.Fatal(err)
	}
	stages, repairs := p.Profile()
	if p.Bytes() != 94 || 4*p.WorkLen4() != 1456 || stages != 3 || repairs != 13 {
		t.Fatal("joint choice", p.Bytes(), stages, repairs)
	}
	radixAudit(t, p, x)
	expectColumnProduct(t, p, m, 1, p.data, x)
}
