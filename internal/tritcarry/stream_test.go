package tritcarry

import (
	"slices"
	"testing"
)

func streamReference(a, b []int8, m, k, n int) []int32 {
	want := make([]int32, m*n)
	for i := range m {
		for c := range n {
			var x int64
			for t, u := range a[i*k : (i+1)*k] {
				x += int64(u) * int64(b[t*n+c])
			}
			want[i*n+c] = int32(x)
		}
	}
	return want
}

func testStreamPlan(t *testing.T, p *WidePlan, b []int8, want []int32, n int, alloc bool) {
	t.Helper()
	m, k := p.core.m, p.core.k
	span := 30
	if p.code == Half87 {
		span = 40
	}
	g := make([]int32, len(want)+2)
	dst := g[1 : len(g)-1]
	saved := slices.Clone(p.core.data)
	for _, rows := range []int{10, span} {
		const guard int32 = 0x50515abc
		for i := range g {
			g[i] = guard
		}
		run := func() {
			if err := p.MulStream(dst, b, n, rows); err != nil {
				t.Fatal(err)
			}
		}
		run()
		if alloc && testing.AllocsPerRun(2, run) != 0 {
			t.Fatalf("allocated m=%d k=%d n=%d code=%d rows=%d", m, k, n, p.code, rows)
		}
		if g[0] != guard || g[len(g)-1] != guard || !slices.Equal(saved, p.core.data) {
			t.Fatalf("overrun or mutated plan m=%d k=%d n=%d rows=%d", m, k, n, rows)
		}
		for i, v := range dst {
			if v != want[i] {
				t.Fatalf("m=%d k=%d n=%d code=%d rows=%d overlap=%v dst[%d]=%d want %d", m, k, n, p.code, rows, p.overlap, i, v, want[i])
			}
		}
	}
}

func TestStreamLayout(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 28, 29, 30, 31, 38, 39, 40, 41, 48, 49, 50, 58, 59, 60, 70, 79, 80, 89, 119, 120, 121, 239, 240, 241, 509} {
		k := 128 * (1 + m%3)
		seed := uint32(13459*m + k)
		draw := func() uint32 {
			seed = 1664525*seed + 1013904223
			return seed >> 8
		}
		a := make([]int8, m*k+3)[3:]
		for i := range a {
			a[i] = int8(draw()%3) - 1
		}
		for _, n := range []int{1, 2} {
			off := 1 + (m+n)%16
			in := make([]int8, off+n*k+1)
			b := in[off : len(in)-1]
			for i := range in {
				in[i] = int8(draw())
			}
			b[0], b[len(b)-1] = -128, 127
			saved := slices.Clone(in)
			want := streamReference(a, b, m, k, n)
			for _, code := range []WideCode{Six, Half87} {
				for _, overlap := range []bool{false, true} {
					p, e := PackColumns(a, m, k, code, overlap)
					if e != nil {
						t.Fatal(e)
					}
					use := overlap && m >= 18 && m%10 >= 8
					if p.overlap != use || p.WorkLen(n) != 0 {
						t.Fatal("unexpected plan", m, k, code, n, overlap)
					}
					testStreamPlan(t, p, b, want, n, m == 5 || m == 19 || m == 40 || m == 41)
					if !slices.Equal(saved, in) {
						t.Fatal("right mutation", m, k, code, n)
					}
				}
			}
		}
	}
}

func TestStreamLimits(t *testing.T) {
	// Exercise both long kernels, the one-group overwrite, and a 511-panel
	// remainder. Reach the positive and negative limits in adjacent rows.
	const m, k = 49, MaxInner
	a := make([]int8, m*k)
	for i := range a {
		a[i] = int8(2*(i/k%2) - 1)
	}
	for _, n := range []int{1, 2} {
		b := make([]int8, n*k)
		for i := range b {
			b[i] = int8(-128 + 255*(i%n))
		}
		want := streamReference(a, b, m, k, n)
		for _, code := range []WideCode{Six, Half87} {
			for _, overlap := range []bool{false, true} {
				p, e := PackColumns(a, m, k, code, overlap)
				if e != nil {
					t.Fatal(e)
				}
				testStreamPlan(t, p, b, want, n, false)
			}
		}
	}
}

func TestStreamReject(t *testing.T) {
	for _, m := range []int{3, 19, 40} {
		a := make([]int8, m*128)
		right := make([]int8, 257)
		dst := make([]int32, 2*m+1)
		for i := range dst {
			dst[i] = -91723
		}
		saved := slices.Clone(dst)
		bad := func(p *WidePlan, d []int32, b []int8, n, rows int) {
			t.Helper()
			if p.MulStream(d, b, n, rows) != ErrShape || !slices.Equal(saved, dst) {
				t.Fatalf("accepted or wrote on error m=%d n=%d rows=%d lengths=%d,%d", m, n, rows, len(d), len(b))
			}
		}
		bad(nil, nil, nil, 1, 10)
		bad(&WidePlan{}, nil, nil, 1, 10)
		for _, code := range []WideCode{Half84, Half87, Six} {
			p, e := PackColumns(a, m, 128, code, true)
			if e != nil {
				t.Fatal(e)
			}
			for _, n := range []int{1, 2} {
				d, b := dst[:m*n], right[:128*n]
				for _, rows := range []int{-1, 0, 1, 9, 10, 11, 20, 30, 40, 50} {
					if code == Six && (rows == 10 || rows == 30) || code == Half87 && (rows == 10 || rows == 40) {
						continue
					}
					bad(p, d, b, n, rows)
				}
				for _, z := range []int{-1, 0, 3, 4, 6, 8} {
					bad(p, d, b, z, 10)
				}
				for _, delta := range []int{-1, 1} {
					bad(p, dst[:len(d)+delta], b, n, 10)
					bad(p, d, right[:len(b)+delta], n, 10)
				}
			}
		}
	}
}

// A single packed plan can switch right widths and readers without
// retaining either the previous raw input or a rearranged right panel.
func TestStreamReuse(t *testing.T) {
	const m, k = 49, 256
	a := make([]int8, m*k)
	for i := range a {
		a[i] = int8((37*i+i/k+i/11)%3 - 1)
	}
	for _, code := range []WideCode{Half87, Six} {
		for _, on := range []bool{false, true} {
			p, e := PackColumns(a, m, k, code, on)
			if e != nil {
				t.Fatal(e)
			}
			b := make([]int8, 4*k)
			y := make([]int32, 4*m)
			w := make([]int8, p.WorkLen(4))
			for epoch, n := range []int{2, 1, 4, 2, 1} {
				for i := range b {
					b[i] = int8(23*i + epoch*51 - 128)
				}
				if n == 4 {
					e = p.Mul(y, b, n, w)
				} else {
					e = p.MulStream(y[:n*m], b[:n*k], n, 10)
				}
				if e != nil || !slices.Equal(y[:n*m], streamReference(a, b, m, k, n)) {
					t.Fatal("switched right", epoch, n, code, on, e)
				}
			}
		}
	}
}
