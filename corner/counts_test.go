package corner

import "testing"

// The cheaper fixed direction for every positive degree sequence
// uses at most (sqrt(k)+1)/2 times as many terms as per-pair choice.
func TestDirectionBound(t *testing.T) {
	for k := 1; k <= 9; k++ {
		var sequences [][]int
		for a := 1; a <= k; a++ {
			for b := a; b <= k; b++ {
				for c := b; c <= k; c++ {
					sequences = append(sequences, []int{a, b, c})
				}
			}
		}
		for _, l := range sequences {
			for _, r := range sequences {
				x, y, s := 0, 0, 0
				for _, a := range l {
					for _, b := range r {
						x += a
						y += b
						s += min(a, b)
					}
				}
				// (2T-S)^2 <= k S^2, with T >= S
				d := 2*min(x, y) - s
				if d < s || d*d > k*s*s {
					t.Fatal(k, l, r, x, y, s)
				}
			}
		}
	}
}

func TestDirectionBoundIsSharp(t *testing.T) {
	for h := 2; h <= 24; h++ {
		k := h * h
		f, g := make([]Entry, 0, k+h), make([]Entry, 0, k+h)
		for i := 0; i < k; i++ {
			f = append(f, Entry{0, int32(i), 1})
			g = append(g, Entry{int32(i), 0, 1})
		}
		for i := 1; i <= h; i++ {
			f = append(f, Entry{int32(i), int32(i), 1})
			g = append(g, Entry{int32(i), int32(i), 1})
		}
		a, _ := New(h+1, k, f)
		b, _ := New(k, h+1, g)
		p, err := Prepare(a, b)
		if err != nil {
			t.Fatal(err)
		}
		c := p.Counts()
		both := c.Rows + c.Cols
		single := uint64((h + 1) * (k + h))
		if 2*single != uint64(h+1)*both || c.Visits != both {
			t.Fatal(h, c, single, both)
		}
	}
}

func TestFullRankOddValues(t *testing.T) {
	for q := 1; q <= 65; q++ {
		v := make([]int32, q*q)
		for i := 1; i <= q; i++ {
			for j := 1; j <= q; j++ {
				v[(i-1)*q+j-1] = int32(1 + 2*i + 2*j + 2*min(i, j))
			}
		}
		a, err := Pack(v, q, q)
		if err != nil || a.Count() != 3*q-2 {
			t.Fatal(q, err)
		}
		p, err := Prepare(a, a)
		if err != nil {
			t.Fatal(err)
		}
		c := p.Counts()
		if c.Rows+c.Cols != uint64(2*q*q+q-2) {
			t.Fatal(q, c)
		}
		dst := make([]int64, q*q)
		if err := p.Mul(dst); err != nil {
			t.Fatal(err)
		}
		for i, w := range direct(v, v, q, q, q) {
			if dst[i] != w {
				t.Fatal(q, i, w, dst[i])
			}
		}
		if q == 48 {
			if ns := testing.AllocsPerRun(100, func() {
				if p.Mul(dst) != nil {
					panic("shape")
				}
			}); ns != 0 {
				t.Fatal(ns)
			}
		}
	}
}
