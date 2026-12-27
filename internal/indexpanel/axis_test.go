//go:build !armprobe

package indexpanel

import (
	"encoding/csv"
	"encoding/json"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
)

// Decode coefficients as integers. No multiplication or histogram code.
func auditAxis(t *testing.T, p *AxisPlan, x []int8) {
	t.Helper()
	if !p.Encoded() {
		if p.Corrections() != 0 || p.Span() != 0 {
			t.Fatal("fallback retained repairs")
		}
		return
	}
	b := p.Span()
	if b < 2 || b > p.m/2 || p.m%b != 0 {
		t.Fatal("invalid shape", p.m, b)
	}
	a := p.m / b
	data := p.data[3:]
	type line [128]int8
	read := func() line {
		var r line
		for _, c := range data[1 : 1+int(data[0])] {
			j := c & 127
			if int(j) >= p.k || r[j] != 0 {
				t.Fatal("bad column", c)
			}
			r[j] = 1 - 2*int8(c>>7)
		}
		data = data[1+int(data[0]):]
		return r
	}
	base := read()
	entries := make([]line, a+b)
	var axis [128]int
	for i := range entries {
		entries[i] = read()
		side := 1
		if i >= a {
			side = 2
		}
		for j, v := range entries[i] {
			if v != 0 {
				if axis[j] != 0 && axis[j] != side {
					t.Fatal("column on both axes")
				}
				axis[j] = side
			}
		}
	}
	if len(data) != 3*p.Corrections() || p.WorkLen4() != 2*(a+b) {
		t.Fatal("layout")
	}
	for row := range p.m {
		for j := range p.k {
			v := base[j] + entries[row/b][j] + entries[a+row%b][j]
			if v < 0 || v > 1 {
				t.Fatal("nonbinary prediction")
			}
			if x[row*p.k+j] == v {
				continue
			}
			if len(data) < 3 || int(data[0])+256*int(data[1]) != row || int(data[2]&127) != j ||
				v+1-2*int8(data[2]>>7) != x[row*p.k+j] {
				t.Fatal("invalid correction", row, j)
			}
			data = data[3:]
		}
	}
	if len(data) != 0 {
		t.Fatal("extraneous repairs")
	}
}

func TestAxisSearch(t *testing.T) {
	rng := rand.New(rand.NewPCG(0x92, 0xe9))
	for test := range 400 {
		a, b, k := 2+rng.IntN(8), 2+rng.IntN(12), 1+rng.IntN(12)
		if test%10 == 0 {
			k = 128
		}
		m := a * b
		x := make([]int8, m*k)
		for j := range k {
			f := rng.Uint64()
			for i := range m {
				r := i / b
				if j%2 == 1 {
					r = i % b
				}
				v := int8(f >> r & 1)
				if rng.IntN(20) < test%10 {
					v ^= 1
				}
				x[i*k+j] = v
			}
		}
		var before int
		for _, price := range []int{3, 11} {
			s, _, err := axisInput(x, m, k, price)
			if err != nil {
				t.Fatal(err)
			}
			c := s.solve(1<<30, false)
			if s.solve(1<<30, true) != c || c.q == 0 || s.solve(c.score, true).q != 0 || s.solve(c.score+1, true) != c {
				t.Fatal(test, price, "unsafe pruning or tie", c)
			}
			if price == 11 && c.errors > before {
				t.Fatal("more repairs at a higher price")
			}
			before = c.errors
			mode := AxisMin
			if price == 11 {
				mode = AxisWork
			}
			p := &AxisPlan{m: m, k: k, data: s.encode(x, c, mode)}
			if p.Corrections() != c.errors || p.Bytes()+4*p.WorkLen4()+(price-3)*c.errors != c.score {
				t.Fatal("inconsistent score", c)
			}
			auditAxis(t, p, x)
			expectColumnProduct(t, p, m, k, p.data, x)
		}
	}
}

func TestAxisPrice(t *testing.T) {
	// A strict switch of direction on the same 10x3 grid.
	var x []int8
	for _, pattern := range []string{"110", "110", "110", "101", "101", "100", "100", "000", "000", "000"} {
		for _, v := range pattern {
			x = append(x, int8(v-'0'))
		}
	}
	for i, price := range []int{3, 11} {
		s, _, _ := axisInput(x, 30, 1, price)
		c := s.try(axisChoice{score: 1 << 30}, 3, false)
		want := []axisChoice{{121 + 25, 8, 3}, {121 + 82, 7, 3}}[i]
		if c != want {
			t.Fatal(price, c, want)
		}
		y := make([]int8, 22)
		for j := range 10 {
			y[j] = 1
		}
		s, _, _ = axisInput(y, 22, 1, price)
		choice := s.solve(1<<30, true)
		if choice.q != []int{11, 2}[i] || choice.errors != 1-i {
			t.Fatal("shape switch", price, choice)
		}
	}
}

func TestAxisDimensions(t *testing.T) {
	for _, shape := range [][2]int{{1, 1}, {19, 3}, {4, 128}, {64, 128}, {65534, 1}, {65535, 3}, {64, 9}} {
		m, k := shape[0], shape[1]
		x := make([]int8, m*k)
		for i := range x {
			if m == 4 || m == 64 && k == 128 || i%k == 0 && i/k%2 == 1 {
				x[i] = 1
			}
		}
		if m > 100 {
			x[len(x)-1] ^= 1
		}
		p, err := PackAxis(x, m, k, AxisMin)
		if err != nil {
			t.Fatal(err)
		}
		auditAxis(t, p, x)
		expectColumnProduct(t, p, m, k, p.data, x)
		if m == 64 && k == 128 && (!p.Encoded() || p.data[3] != 128) {
			t.Fatal("128 base IDs")
		}
		if m == 65534 && (!p.Encoded() || p.Corrections() != 1) {
			t.Fatal("16-bit repair", p.Span(), p.Corrections())
		}
	}
	for _, test := range []struct {
		x    []int8
		m, k int
		mode AxisMode
	}{
		{nil, 1, 1, AxisMin}, {nil, 0, 1, AxisMin}, {nil, 65536, 1, AxisMin},
		{nil, 1, 129, AxisMin}, {nil, 1, 0, AxisMin}, {[]int8{-1}, 1, 1, AxisMin},
		{[]int8{2}, 1, 1, AxisWork}, {[]int8{1}, 1, 1, 0}, {[]int8{1}, 1, 1, 4},
	} {
		if _, e := PackAxis(test.x, test.m, test.k, test.mode); e != ErrShape {
			t.Fatal("bad shape", test)
		}
	}
	p, _ := PackAxis([]int8{0, 1, 0, 1}, 4, 1, AxisMin)
	w := make([]uint32, p.WorkLen4())
	if p.Mul4(nil, nil, nil) != ErrShape || p.Mul4(make([]int32, 16), make([]int8, 3), w) != ErrShape ||
		p.Mul4(make([]int32, 16), make([]int8, 4), w[1:]) != ErrShape ||
		(*AxisPlan)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("mul shape")
	}
}

// Optional test vectors are produced by a separate exhaustive enumerator.
func TestAxisVectors(t *testing.T) {
	name := os.Getenv("FMATRIX_AXIS_VECTORS")
	if name == "" {
		t.Skip("optional axis enumerator")
	}
	f, e := os.Open(name)
	if e != nil {
		t.Fatal(e)
	}
	defer f.Close()
	d := json.NewDecoder(f)
	n := 0
	for d.More() {
		var test struct {
			Name    string
			Rows    []string
			Factors []struct{ B, Total int }
		}
		if e = d.Decode(&test); e != nil {
			t.Fatal(e)
		}
		m, k := len(test.Rows), len(test.Rows[0])
		x := make([]int8, 0, m*k)
		for _, row := range test.Rows {
			for _, z := range row {
				x = append(x, int8(z-'0'))
			}
		}
		s, _, e := axisInput(x, m, k, 3)
		if e != nil {
			t.Fatal(e)
		}
		for _, shape := range test.Factors {
			c := s.try(axisChoice{score: 1 << 30}, shape.B, false)
			if c.score != shape.Total {
				t.Fatal(test.Name, shape, c)
			}
			p := &AxisPlan{m: m, k: k, data: s.encode(x, c, AxisMin)}
			auditAxis(t, p, x)
			n++
		}
	}
	if n < 5 {
		t.Fatal("empty enumeration")
	}
	t.Log("independent fixed shapes", n)
}

func TestAxisOracle(t *testing.T) {
	path := os.Getenv("FMATRIX_AXIS_ORACLE")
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
		t.Fatal("oracle size", e)
	}
	for _, r := range rows[1:] {
		v := func(i int) int {
			n, e := strconv.Atoi(r[i])
			if e != nil {
				t.Fatal(e)
			}
			return n
		}
		raw, e := os.ReadFile(filepath.Join(os.Getenv("FMATRIX_AXIS_INPUTS"), r[0]+".pmm1"))
		if e != nil {
			t.Fatal(e)
		}
		m, k, mode := v(1), v(2), AxisMode(v(3))
		x := make([]int8, m*k)
		for i := range x {
			x[i] = int8(raw[64+i])
		}
		p, e := PackAxis(x, m, k, mode)
		if e != nil || p.Encoded() != (v(4) == 1) || p.Bytes() != v(5) || 4*p.WorkLen4() != v(6) ||
			p.Corrections() != v(7) || p.Span() != v(8) {
			t.Fatal("oracle mismatch", r, p, e)
		}
		auditAxis(t, p, x)
		expectColumnProduct(t, p, m, k, p.data, x)
		if mode == AxisMin {
			y, e := PackAxis(x, m, k, AxisMinGo)
			if e != nil || p.Encoded() != y.Encoded() || p.Encoded() && !slices.Equal(p.data[1:], y.data[1:]) {
				t.Fatal("different portable plan")
			}
			expectColumnProduct(t, y, m, k, y.data, x)
		}
	}
	t.Log("verified independent axis profiles", len(rows)-1)
}
