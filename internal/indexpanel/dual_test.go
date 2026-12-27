//go:build !armprobe

package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

func checkDualSearch(t *testing.T, x []int8, m, k, c int, small bool) {
	t.Helper()
	b, d, e := axisInput(x, m, k, c)
	if e != nil {
		t.Fatal(e)
	}
	u := dualSearch{raggedBuilder: newRagged(b), x: x}
	const budget = 1 << 28
	var raw dualFlow
	best := [2]axisChoice{{score: budget}, {score: budget}}
	for q := 2; q < m; q++ {
		s := shapeForWidth(m, q)
		total := radixBill{units: 4}
		for j := range k {
			var z radixBill
			if small {
				z, _ = literalDual(x, m, k, j, q, c)
			} else {
				z, _, _ = raw.column(x, m, k, j, q, c, radixInfinity, nil, nil)
			}
			f, g := u.dualCoarse(j, s), u.dualBound(j, s)
			if z.less(f) || z.less(g) || s.a == 2 && z != g {
				t.Fatal("invalid bound", m, k, j, q, c, z, f, g)
			}
			total = total.add(z)
		}
		for i, unit := range []int{1, 9} {
			a := axisChoice{total.units + unit*(s.a+q), total.errors, q}
			if a.better(best[i]) {
				best[i] = a
			}
		}
	}
	limit := (m + 2048) * ((k + 7) / 8)
	if d >= 0 {
		limit = d * m
	}
	for i, unit := range []int{1, 9} {
		answer := best[i]
		got, _ := u.solve(budget, unit)
		if got != answer {
			t.Fatal("search", m, k, c, unit, answer, got)
		}
		if z, _ := u.solve(answer.score, unit); z.q != 0 {
			t.Fatal("fallback tie", m, c, unit, z, answer)
		}
		if small {
			continue
		}
		mode := AxisMin
		if c == 11 {
			mode = AxisWork
		}
		data := u.encode(got, unit, mode)
		p := &RaggedPlan{m: m, k: k, data: data}
		if p.Corrections() != answer.errors || p.Bytes()+(unit-1)*(answer.q+(m+answer.q-1)/answer.q)+(c-3)*p.Corrections() != got.score {
			t.Fatal("dual size", m, k, c, unit, answer)
		}
		expectColumnProduct(t, p, m, k, data, x)
		expectColumnProduct(t, p.Inside(true), m, k, data, x)
		if unit == 9 {
			h, e := PackDual(x, m, k, mode)
			if e != nil || h.Encoded() != (answer.score < limit) {
				t.Fatal("dual acceptance", m, k, e)
			}
			expectColumnProduct(t, h, m, k, h.data, x)
			if c == 3 {
				g, e := PackDual(x, m, k, AxisMinGo)
				if e != nil || h.Encoded() != g.Encoded() || h.Encoded() && !bytes.Equal(h.data[1:], g.data[1:]) {
					t.Fatal("Go parity")
				}
				expectColumnProduct(t, g, m, k, g.data, x)
			}
		} else {
			h, e := PackDualInside(x, m, k, mode)
			if e != nil || h.Encoded() != (answer.score < limit) {
				t.Fatal("dual inside acceptance", m, k, e)
			}
			expectColumnProduct(t, h, m, k, h.p.data, x)
		}
	}
}

func TestDualSearch(t *testing.T) {
	total := 0
	for m := 3; m <= 10; m++ {
		x := make([]int8, m)
		for mask := 0; mask < 1<<m; mask++ {
			for i := range x {
				x[i] = int8(mask >> i & 1)
			}
			for _, c := range []int{3, 11} {
				checkDualSearch(t, x, m, 1, c, true)
				total++
			}
		}
	}
	rng := rand.New(rand.NewPCG(20261227, 1818))
	for i := range 50 {
		m, k := 3+rng.IntN(75), 1+rng.IntN(14)
		if i == 0 {
			m, k = 71, 128
		}
		x := make([]int8, m*k)
		for j := range x {
			v := rng.IntN(2)
			if i%3 == 0 {
				v = rng.IntN(12) / 11
			}
			if i%3 == 1 {
				v = 0
				if (j/k)/8 == j%k%5 || j/k%8 == j%k%3 {
					v = 1
				}
			}
			x[j] = int8(v)
		}
		for _, c := range []int{3, 11} {
			checkDualSearch(t, x, m, k, c, false)
		}
	}
	t.Log(total*2, "all-width optima and fallback ties, 200 multicolumn objectives")
}

func TestDualDoublePatch(t *testing.T) {
	const k = 128
	for _, x := range []string{"011100100", "100011011", "1111001000"} {
		m := len(x)
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8(x[i/k] - '0')
		}
		b, _, _ := axisInput(a, m, k, 3)
		u := dualSearch{raggedBuilder: newRagged(b), x: a}
		v, _ := literalDual(a, m, k, 0, 3, 3)
		q := 3
		z := axisChoice{4 + 9*((m+q-1)/q+q) + k*v.units, k * v.errors, q}
		for _, mode := range []AxisMode{AxisMin, AxisMinGo} {
			data := u.encode(z, 9, mode)
			r := &RaggedPlan{m: m, k: k, data: data}
			if r.Corrections() != k*v.errors {
				t.Fatal("repair count")
			}
			expectColumnProduct(t, r, m, k, data, a)
			expectColumnProduct(t, r.Inside(true), m, k, data, a)
			expectColumnProduct(t, r.Inside(false), m, k, data, a)
		}
	}
}

func TestDualWords(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261227, 582))
	var flow dualFlow
	for _, m := range []int{31, 32, 33, 255, 512, 1024, 2047, 4096} {
		for pattern := range 4 {
			x := make([]int8, m)
			for i := range x {
				switch pattern {
				case 0:
					x[i] = int8(rng.IntN(2))
				case 1:
					x[i] = int8((i / 17) & 1)
				case 2:
					x[i] = int8(1 - rng.IntN(20)/19)
				case 3:
					if i%11 == 1 || i/11%3 == 0 {
						x[i] = 1
					}
				}
			}
			b, _, _ := axisInput(x, m, 1, 3)
			u := newRagged(b)
			for _, width := range []int{8, 11, 13, 15, 19} {
				d, v := u.dualDiversity(0, width, make([]uint32, 1<<(width-5)))
				words := map[string]bool{}
				for i := width; i <= m; i++ {
					bytes := make([]byte, width)
					for j, w := range x[i-width : i] {
						bytes[j] = byte(w)
					}
					words[string(bytes)] = true
				}
				tot := 0
				for i := 0; i < m; i += 8 {
					n, w := min(8, m-i), 0
					for _, c := range x[i : i+n] {
						w += int(c)
					}
					tot += min(w, n-w)
				}
				if d != len(words) || v != tot {
					t.Fatal("diversity", width, m, d, len(words), v, tot)
				}
				small, large := dualWordPrices(m, width, d, v, 3)
				for _, q := range []int{2, 11, 19, m / 2, m - 2} {
					exact, _, ok := flow.column(x, m, 1, 0, q, 3, radixInfinity, nil, nil)
					bound := large
					if q < width {
						bound = small
					}
					if !ok || bound > exact.units {
						t.Fatal(m, width, q, small, large, exact)
					}
				}
			}
		}
	}
}

func TestDualShapes(t *testing.T) {
	for _, m := range []int{1, 2, 3} {
		x := make([]int8, m)
		z, e := PackDual(x, m, 1, AxisMin)
		if e != nil || z.Encoded() {
			t.Fatal(e)
		}
		expectColumnProduct(t, z, m, 1, nil, x)
	}
	if _, e := PackDualInside([]int8{2}, 1, 1, AxisMin); e != ErrShape {
		t.Fatal("nonbinary")
	}
	if _, e := PackDual(nil, 65536, 1, AxisMin); e != ErrShape {
		t.Fatal("height")
	}
	if _, e := PackDual([]int8{0}, 1, 1, 0); e != ErrShape {
		t.Fatal("mode")
	}
}
