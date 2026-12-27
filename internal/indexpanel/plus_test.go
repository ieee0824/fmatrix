//go:build !armprobe || paintprobe

package indexpanel

import (
	"math"
	"slices"
	"testing"
)

// Compare both kernels to the original matrix. For the inclusion
// example, batches of four basis vectors exercise every coefficient.
func checkPlus(t *testing.T, p *PlusPlan, a []int8, basis bool) {
	t.Helper()
	m, k := p.m, p.k
	if len(p.tree)%2 != 0 || p.Slots() > 376 || p.WorkLen4() != 2*p.Slots() ||
		p.WorkspaceBytes() != 8*p.Slots() || p.Bytes() != len(p.code)+len(p.tree)+len(p.lookup) {
		t.Fatal("sizes", p.Slots(), p.Bytes())
	}
	if p.compact {
		if len(p.code) != (12*m+7)/8 || m%2 != 0 && p.code[len(p.code)-1]&0xf0 != 0 {
			t.Fatal("compact stream")
		}
	} else if len(p.code) != 2*m || len(p.lookup) != 0 {
		t.Fatal("full stream")
	}
	b := make([]int8, 4*k)
	wbuf := make([]uint32, p.WorkLen4()+2)
	dbuf := make([]int32, 4*m+2)
	w := wbuf[1 : len(wbuf)-1 : len(wbuf)-1]
	dst := dbuf[1 : len(dbuf)-1 : len(dbuf)-1]
	want := make([]int32, 4*m)
	run := func(trial int) {
		t.Helper()
		before := slices.Clone(b)
		for step, mul := range []func([]int32, []int8, []uint32) error{p.MulGo4, p.Mul4} {
			for i := range wbuf {
				wbuf[i] = 0x80018001 + uint32(step)
			}
			for i := range dbuf {
				dbuf[i] = -100001
			}
			if err := mul(dst, b, w); err != nil {
				t.Fatal(trial, step, err)
			}
			if wbuf[0] != 0x80018001+uint32(step) || wbuf[len(wbuf)-1] != wbuf[0] ||
				dbuf[0] != -100001 || dbuf[len(dbuf)-1] != dbuf[0] || !slices.Equal(b, before) {
				t.Fatal("guard or input modified", trial, step)
			}
			for i, x := range want {
				if dst[i] != x {
					t.Fatalf("compact=%v trial=%d kernel=%d row=%d lane=%d: got %d want %d",
						p.compact, trial, step, i/4, i%4, dst[i], x)
				}
			}
		}
	}
	for i := range k {
		b[4*i], b[4*i+1] = -128, 127
		b[4*i+2], b[4*i+3] = int8(81*i-103), int8(59*i+19)
	}
	for pos, selected := range a {
		if selected != 0 {
			for lane := range 4 {
				want[4*(pos/k)+lane] += int32(b[4*(pos%k)+lane])
			}
		}
	}
	run(-1)
	if basis {
		for j := 0; j < k; j += 4 {
			clear(b)
			clear(want)
			for lane := 0; lane < 4 && j+lane < k; lane++ {
				b[4*(j+lane)+lane] = 1
				for row := range m {
					want[4*row+lane] = int32(a[row*k+j+lane])
				}
			}
			run(j)
		}
	}
}

func TestPackPlusExample(t *testing.T) {
	a := makePaintExample()
	for _, compact := range []bool{false, true} {
		input := slices.Clone(a)
		p, err := PackPlus(input, 3840, 128, 64, 56, compact)
		if err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(input, a) {
			t.Fatal("input modified")
		}
		clear(input)
		size := 8192
		if compact {
			size = 6784
		}
		if p.Compact() != compact || p.Rows() != 3840 || p.Bytes() != size ||
			p.Slots() != 376 || p.WorkspaceBytes() != 3008 || len(p.tree) != 512 {
			t.Fatal("inclusion example", compact, p.Bytes(), p.Slots(), len(p.tree))
		}
		if compact && (len(p.lookup) != 512 || p.lookup[510] != 255) {
			t.Fatal("last sum index")
		}
		checkPlus(t, p, a, true)
	}
}

func TestPackPlusReuse(t *testing.T) {
	// Two right neighbors share one sum. The pair (3,5) occurs with
	// three different colors and also as a plain row. There is a
	// hole in each part, and the first local selector starts at 56
	// even though there are just three right columns.
	pattern := [][]int{
		{3, 5, 7}, {3, 6, 7}, {3, 5, 8}, {3, 5, 9}, {3, 5},
		{3, 6, 7}, {1, 6, 9}, {0, 5}, {1, 6}, {3, 5, 9},
	}
	for _, compact := range []bool{false, true} {
		var rows [][]int
		for m := 1; m <= 21; m++ {
			rows = append(rows, pattern[(m-1)%len(pattern)])
			a := makePaintRows(10, rows...)
			p, err := PackPlus(a, m, 10, 4, 3, compact)
			if err != nil {
				t.Fatal(m, err)
			}
			if m >= 7 && (!slices.Equal(p.tree, []byte{3, 7, 3, 8, 3, 9, 1, 9}) || p.Slots() != 11) {
				t.Fatal("reused sum", m, p.tree, p.Slots())
			}
			if !compact && !slices.Equal(p.code[:2], []byte{7, 4}) {
				t.Fatal("first absolute selector", m)
			}
			if compact && (p.code[0] != 3 || p.code[1]&15 != 14 ||
				!slices.Equal(p.lookup[24:26], []byte{0, 5})) {
				t.Fatal("first local selector", m)
			}
			checkPlus(t, p, a, false)
		}
		for _, k := range []int{2, 120} {
			left := 1
			if k == 120 {
				left = 64
			}
			a := makePaintRows(k, []int{left - 1, k - 1})
			p, err := PackPlus(a, 1, k, left, k-left, compact)
			if err != nil || p.Bytes() != 2 || p.Slots() != k || len(p.lookup) != 0 {
				t.Fatal("no colored rows", k, err)
			}
			if k == 120 {
				want := []byte{0x3f, 0xdc}
				if compact {
					want = []byte{0xff, 0x0d}
				}
				if !slices.Equal(p.code, want) {
					t.Fatal("raw selector at field limits", p.code)
				}
			}
			checkPlus(t, p, a, false)
		}
	}
}

func TestPackPlusReject(t *testing.T) {
	for _, tc := range []struct {
		a                 []int8
		m, k, left, right int
	}{
		{nil, 0, 2, 1, 1},
		{nil, math.MaxInt, 2, 1, 1},
		{nil, 1, 0, 1, 1},
		{nil, 1, math.MaxInt, 1, 1},
		{[]int8{1, 1}, 1, 2, 0, 1},
		{[]int8{1, 1}, 1, 2, 1, 0},
		{[]int8{1, 1}, 1, 2, 1, 2},
		{[]int8{1}, 1, 2, 1, 1},
		{[]int8{1, 1, 0}, 1, 2, 1, 1},
		{[]int8{-1, 1}, 1, 2, 1, 1},
		{[]int8{1, 0}, 1, 2, 1, 1},
		{[]int8{1, 1, 1, 1}, 1, 4, 1, 1},
		{makePaintRows(66, []int{0, 65}), 1, 66, 65, 1},
		{makePaintRows(58, []int{0, 1}), 1, 58, 1, 57},
		{makePaintRows(11, []int{0, 1, 10}), 1, 11, 1, 1},
		// Five different pairs even though all use the same sum.
		{makePaintRows(7, []int{0, 1, 6}, []int{0, 2, 6}, []int{0, 3, 6}, []int{0, 4, 6}, []int{0, 5, 6}), 5, 7, 1, 5},
	} {
		for _, compact := range []bool{false, true} {
			if p, err := PackPlus(tc.a, tc.m, tc.k, tc.left, tc.right, compact); err != ErrShape || p != nil {
				t.Fatal("invalid input accepted", tc, compact, err)
			}
		}
	}
	for _, p := range []*PlusPlan{nil, {}} {
		if p.Mul4(nil, nil, nil) != ErrShape || p.MulGo4(nil, nil, nil) != ErrShape {
			t.Fatal("uninitialized plan")
		}
	}
	p, err := PackPlus([]int8{1, 1, 1}, 1, 3, 1, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	b, dst, work := make([]int8, 12), make([]int32, 4), make([]uint32, p.WorkLen4()+1)
	for _, mul := range []func([]int32, []int8, []uint32) error{p.Mul4, p.MulGo4} {
		if mul(dst[:3], b, work) != ErrShape || mul(dst, b[:11], work) != ErrShape ||
			mul(dst, b, work[:len(work)-2]) != ErrShape {
			t.Fatal("invalid execution sizes")
		}
		work[len(work)-1] = 12345
		if mul(dst, b, work) != nil || work[len(work)-1] != 12345 {
			t.Fatal("oversized work")
		}
	}
}
