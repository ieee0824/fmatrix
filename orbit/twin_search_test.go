package orbit

import (
	"math/rand/v2"
	"testing"
)

func TestTwinBandCounts(t *testing.T) {
	for _, tc := range []struct {
		m, n         int
		digits       []int64
		count, tight int
	}{
		{3, 3, []int64{0, 1}, 512, 488},
		{2, 3, []int64{0, 1, -1}, 729, 729},
		{2, 3, []int64{0, 1, 2}, 729, 729},
		{2, 3, []int64{0, 1 << 62, -1 << 62, -1 << 63}, 4096, 4096},
		{3, 3, []int64{0, 1, -1}, 19683, 14403},
		{2, 3, []int64{0, 1, -1, 2, -2}, 15625, 15625},
	} {
		m, n := tc.m, tc.n
		a := make([]int64, m*n)
		rs, cs := twinSmallTrees(m), twinSmallTrees(n)
		tight, hit, cert := 0, 0, 0
		gap := 0
		for k := range tc.count {
			twinDigits(a, k, tc.digits)
			best := twinSmallBest(a, m, n, rs, cs)
			p, err := CompileTwin(a, m, n, TwinOptions{Bands: 3, Rounds: 2})
			if err != nil {
				t.Fatal(err)
			}
			u, v := p.Operations()
			if p.Lower() > best || u+v < best || u+v > 2*m*n {
				t.Fatal(a, best, p)
			}
			gap = max(gap, u+v-best)
			if p.Lower() == best {
				tight++
			}
			if u+v == best {
				hit++
			}
			if u+v == p.Lower() {
				cert++
			}
			x := []int64{1<<62 + 3, -1 << 63, -71823}
			y := make([]int64, m)
			if e := p.Mul(y, x, 1, make([]int64, n)); e != nil {
				t.Fatal(e)
			}
			for i, want := range twinDirect(a, x, m, n, 1) {
				if y[i] != want {
					t.Fatal(a, p)
				}
			}
		}
		t.Log(tc.digits, m, n, tc.count, "tight", tight, "attained", hit, "certified", cert, "max gap", gap)
		if tight != tc.tight || cert > hit || cert > tight {
			t.Fatal(tc)
		}
	}
}

func TestTwinOneSided(t *testing.T) {
	rnd := rand.New(rand.NewPCG(6841, 981487))
	for trial := range 96 {
		m, n := 1+rnd.IntN(11), 1+rnd.IntN(14)
		a := make([]int64, m*n)
		at := make([]int64, m*n)
		for k := range a {
			if trial%5 == 0 {
				a[k] = int64(rnd.Uint64())
			} else {
				a[k] = int64(rnd.IntN(5) - 2)
			}
			at[k%n*m+k/n] = a[k]
		}
		opt := Options{Search: Exact, Objective: Arithmetic}
		one, e := CompileGroups(a, m, n, nil, 0, opt)
		if e != nil {
			t.Fatal(e)
		}
		two, e := CompileGroups(at, n, m, nil, 0, opt)
		if e != nil {
			t.Fatal(e)
		}
		floor, e := TwinLower(a, m, n)
		if e != nil {
			t.Fatal(e)
		}
		var first int
		for _, r := range []int{1, 2, 5} {
			p, err := CompileTwin(a, m, n, TwinOptions{Rounds: r})
			if err != nil {
				t.Fatal(err)
			}
			x, y := p.Operations()
			if x+y > min(one.Stats().Price, two.Stats().Price) || p.Lower() < floor || r > 1 && x+y > first {
				t.Fatal(m, n, a, x, y, one.Stats(), two.Stats(), first)
			}
			first = x + y
			checkTwin(t, p, a, m, n, false)
		}
	}
	for _, opt := range []TwinOptions{{Bands: -1}, {Rounds: -1}, {Rounds: maxElements + 1}} {
		if _, e := CompileTwin([]int64{7}, 1, 1, opt); e != ErrShape {
			t.Fatal(opt, e)
		}
	}
	if _, err := CompileTwin(nil, 0, 4, TwinOptions{}); err != ErrShape {
		t.Fatal(err)
	}
}

func TestTwinRelaxationGaps(t *testing.T) {
	for _, tc := range []struct {
		a                []int64
		m, n, lower, opt int
	}{
		{[]int64{0, 1, 1, 1, 0, 1, 1, 1, 0}, 3, 3, 8, 12},
		{[]int64{-1, 1, 1, 1, 1, 1, 0, 0}, 2, 4, 8, 9},
	} {
		p, e := CompileTwin(tc.a, tc.m, tc.n, TwinOptions{Bands: 4, Rounds: 2})
		if e != nil {
			t.Fatal(e)
		}
		a, b := p.Operations()
		if p.Lower() != tc.lower || a+b < tc.opt {
			t.Fatal(tc, p)
		}
		checkTwin(t, p, tc.a, tc.m, tc.n, false)
	}
}
