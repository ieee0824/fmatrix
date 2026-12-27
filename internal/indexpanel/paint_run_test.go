//go:build !armprobe || paintprobe

package indexpanel

import (
	"slices"
	"testing"
)

func checkPaintRun(t *testing.T, a []int8, k, left, right int, basis bool) {
	t.Helper()
	m := len(a) / k
	for _, compact := range []bool{false, true} {
		if compact && right > 64 {
			continue // The 253-word case needs full selectors.
		}
		p, err := PackPaint(a, m, k, left, right, compact)
		if err != nil {
			t.Fatal(m, k, compact, err)
		}
		wbuf := make([]uint32, p.WorkLen4()+2)
		dbuf := make([]int32, 4*m+2)
		bbuf := make([]int8, 4*k+2)
		w := wbuf[1 : len(wbuf)-1 : len(wbuf)-1]
		dst := dbuf[1 : len(dbuf)-1 : len(dbuf)-1]
		b := bbuf[1 : len(bbuf)-1 : len(bbuf)-1]
		want := make([]int32, 4*m)
		table := make([]uint32, len(w))
		check := func(trial int) {
			clear(want)
			for off, x := range a {
				if x != 0 {
					for lane := range 4 {
						want[4*(off/k)+lane] += int32(b[4*(off%k)+lane])
					}
				}
			}
			before := slices.Clone(bbuf)
			for step, run := range []func([]int32, []int8, []uint32) error{p.MulGo4, p.Mul4} {
				for j := range wbuf {
					wbuf[j] = 0x89abcdef + uint32(step)
				}
				for j := range dbuf {
					dbuf[j] = -1234567
				}
				if err := run(dst, b, w); err != nil {
					t.Fatal(m, k, compact, trial, step, err)
				}
				if wbuf[0] != 0x89abcdef+uint32(step) || wbuf[len(wbuf)-1] != wbuf[0] ||
					dbuf[0] != -1234567 || dbuf[len(dbuf)-1] != dbuf[0] || !slices.Equal(before, bbuf) {
					t.Fatalf("guard or source changed: m=%d compact=%v trial=%d step=%d", m, compact, trial, step)
				}
				if step == 0 {
					copy(table, w)
				} else if !slices.Equal(table, w) {
					t.Fatalf("dictionary mismatch: m=%d compact=%v trial=%d", m, compact, trial)
				}
				for j, v := range dst {
					if v != want[j] {
						t.Fatalf("m=%d k=%d compact=%v trial=%d step=%d row=%d lane=%d: got %d want %d",
							m, k, compact, trial, step, j/4, j%4, v, want[j])
					}
				}
			}
		}
		for i := range k {
			b[4*i], b[4*i+1] = -128, 127
			b[4*i+2], b[4*i+3] = int8(i*137+31), int8(i*11-92)
		}
		check(-2)
		// Alternating extreme colors exercise long paths, including
		// negative corrections whose magnitude is greater than 127.
		for i := range b {
			b[i] = -128
			if (i/4+i%4)&1 != 0 {
				b[i] = 127
			}
		}
		check(-1)
		if basis {
			for j := 0; j < k; j += 4 {
				clear(b)
				for lane := 0; lane < 4 && j+lane < k; lane++ {
					b[4*(j+lane)+lane] = 1
				}
				check(j)
			}
		}
	}
}

func TestPaintRun(t *testing.T) {
	checkPaintRun(t, makePaintExample(), 128, 64, 56, true)
	// No tree or compact lookup. Both six-bit fields reach 63.
	checkPaintRun(t, makePaintRows(128, []int{63, 127}, []int{6, 78}, []int{1, 64}), 128, 64, 64, false)
	// Distinct components, inactive left keys, and a nontrivial
	// discovery order. Exercise every short full and packed tail.
	pattern := [][]int{
		{3, 7, 10}, {5, 7, 11}, {4, 8}, {5, 9, 12}, {2, 9, 13},
		{2, 6, 10}, {0, 8, 12}, {0, 8}, {3, 7}, {1, 9},
	}
	var rows [][]int
	for m := 1; m <= 21; m++ {
		rows = append(rows, pattern[(m-1)%len(pattern)])
		checkPaintRun(t, makePaintRows(14, rows...), 14, 6, 4, false)
	}
	// The path uses 124 edges. Its final left slot has no unused
	// parent value nearby to hide a short or reordered traversal.
	rows = nil
	for i := range 62 {
		rows = append(rows, []int{i, 64 + i, 126}, []int{i + 1, 64 + i, 127})
	}
	rows = append(rows, []int{63, 125})
	checkPaintRun(t, makePaintRows(128, rows...), 128, 64, 62, false)
	// Right field 63 in the compact lookup, then absolute slot 252
	// in full rows. Every right correction is exactly zero here.
	for _, r := range []int{32, 126} {
		rows = nil
		for j := range r {
			rows = append(rows, []int{0, 1 + j, 1 + r})
		}
		checkPaintRun(t, makePaintRows(r+2, rows...), r+2, 1, r, false)
	}
}

func TestPaintRunShape(t *testing.T) {
	for _, compact := range []bool{false, true} {
		p, err := PackPaint([]int8{1, 1, 1}, 1, 3, 1, 1, compact)
		if err != nil {
			t.Fatal(err)
		}
		b, dst, w := make([]int8, 12), make([]int32, 4), make([]uint32, p.WorkLen4()+1)
		for _, run := range []func([]int32, []int8, []uint32) error{p.MulGo4, p.Mul4} {
			if run(dst[:3], b, w) != ErrShape || run(make([]int32, 5), b, w) != ErrShape ||
				run(dst, b[:11], w) != ErrShape || run(dst, make([]int8, 13), w) != ErrShape ||
				run(dst, b, w[:len(w)-2]) != ErrShape {
				t.Fatal("bad shape accepted", compact)
			}
			w[len(w)-1] = 98765
			if run(dst, b, w) != nil || w[len(w)-1] != 98765 {
				t.Fatal("extra work", compact)
			}
		}
	}
	for _, p := range []*PaintPlan{nil, {}} {
		if p.MulGo4(nil, nil, nil) != ErrShape || p.Mul4(nil, nil, nil) != ErrShape {
			t.Fatal("uninitialized plan accepted")
		}
	}
}
