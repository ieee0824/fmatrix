package ddc

import (
	"math"
	"math/rand"
	"reflect"
	"slices"
	"testing"
)

func reference(a []int8, b []int64, m, k, n int) []int64 {
	dst := make([]int64, m*n)
	for r := 0; r < m; r++ {
		for j := 0; j < n; j++ {
			var s uint64
			for c := 0; c < k; c++ {
				s += uint64(int64(a[r*k+c])) * uint64(b[c*n+j])
			}
			dst[r*n+j] = int64(s)
		}
	}
	return dst
}

func counts(a []int8, m, k, width int) (dictAdds, outAdds, muls uint64) {
	active := make([]int, m)
	for left := 0; left < k; left += width {
		w := min(k-left, width)
		uniq := map[string]bool{}
		for r := 0; r < m; r++ {
			key := make([]byte, w)
			nonzero, nonunit := 0, 0
			for i, v := range a[r*k+left : r*k+left+w] {
				key[i] = byte(v)
				if v != 0 {
					nonzero++
					if v != 1 {
						nonunit++
					}
				}
			}
			if nonzero == 0 {
				continue
			}
			active[r]++
			if !uniq[string(key)] {
				uniq[string(key)] = true
				dictAdds += uint64(nonzero - 1)
				muls += uint64(nonunit)
			}
		}
	}
	for _, v := range active {
		if v > 1 {
			outAdds += uint64(v - 1)
		}
	}
	return
}

func check(t *testing.T, p *Plan, a []int8, m, k, w int) {
	t.Helper()
	da, oa, mul := counts(a, m, k, w)
	rng := rand.New(rand.NewSource(211))
	for _, n := range []int{1, 2, 4, 7} {
		st, err := p.Stats(n)
		if err != nil {
			t.Fatal(err)
		}
		if st.DictionaryAdds != da*uint64(n) || st.OutputAdds != oa*uint64(n) || st.Additions != (da+oa)*uint64(n) || st.Multiplications != mul*uint64(n) {
			t.Fatalf("counts %d %d %d n=%d stats=%+v", da, oa, mul, n, st)
		}
		if st.WorkWords != st.PeakPatterns*n || st.WorkBytes != uint64(8*p.WorkLen(n)) ||
			st.PayloadBytes != st.DictionaryBytes+st.IDBytes+st.MaskBytes ||
			st.RetainedBytes != st.MetadataBytes+st.PayloadBytes {
			t.Fatalf("retention %+v", st)
		}
		b, dst := make([]int64, k*n), make([]int64, m*n)
		work := make([]int64, p.WorkLen(n)+1)
		for round := 0; round < 3; round++ {
			for i := range b {
				b[i] = int64(rng.Uint64())
				if i%13 == 0 {
					b[i] = math.MinInt64
				}
				if i%13 == 1 {
					b[i] = math.MaxInt64
				}
			}
			for i := range work {
				work[i] = 0x34567
			}
			for i := range dst {
				dst[i] = -123
			}
			expected := reference(a, b, m, k, n)
			old := slices.Clone(b)
			if err := p.Mul(dst, b, work, n); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(dst, expected) || !slices.Equal(b, old) || work[len(work)-1] != 0x34567 {
				t.Fatalf("m=%d k=%d width=%d n=%d dst=%v want=%v", m, k, w, n, dst, expected)
			}
		}
	}
}

func TestSigned(t *testing.T) {
	rng := rand.New(rand.NewSource(111))
	vals := []int8{0, 0, 0, 0, 1, 1, -1, -128, 127, 3, -11}
	for _, k := range []int{1, 7, 16, 35} {
		const m = 13
		a := make([]int8, m*k)
		for i := range a {
			a[i] = vals[rng.Intn(len(vals))]
		}
		clear(a[:k])
		copy(a[2*k:3*k], a[k:2*k])
		for _, w := range []int{1, 3, 4, 8, 16, 32, k, k + 2} {
			input := slices.Clone(a)
			p, err := Pack(input, m, k, w)
			if err != nil {
				t.Fatal(err)
			}
			clear(input)
			check(t, p, a, m, k, w)
		}
	}
}

func TestPacked(t *testing.T) {
	const m, k = 17, 35
	rng := rand.New(rand.NewSource(303))
	a := make([]int8, m*k)
	rb, cb := (k+7)/8, (m+7)/8
	rows, cols := make([]byte, m*rb), make([]byte, k*cb)
	for r := 0; r < m; r++ {
		rows[r*rb+rb-1] = 0xf8 // deliberately dirty high padding
		for c := 0; c < k; c++ {
			cols[c*cb+cb-1] |= 0xfe
			if r != 5 && rng.Intn(4) == 0 {
				a[r*k+c] = 1
				rows[r*rb+c/8] |= 1 << uint(c%8)
				cols[c*cb+r/8] |= 1 << uint(r%8)
			}
		}
	}
	for _, w := range []int{1, 3, 4, 8, 13, 16, 32, k, k + 2} {
		pa, e1 := PackBinary(a, m, k, w)
		pr, e2 := PackBits(rows, m, k, w)
		pc, e3 := PackBitColumns(cols, m, k, w)
		if e1 != nil || e2 != nil || e3 != nil || !reflect.DeepEqual(pa, pr) || !reflect.DeepEqual(pa, pc) {
			t.Fatalf("binary encoders disagree width=%d errs=%v %v %v", w, e1, e2, e3)
		}
		check(t, pa, a, m, k, w)
		p, err := Pack(a, m, k, w)
		if err != nil {
			t.Fatal(err)
		}
		check(t, p, a, m, k, w)
	}
}

func TestMixedAndEmpty(t *testing.T) {
	// First group writes rows 0 and 3, second writes row 1 and adds to row
	// 0, third is empty. Row 2 must be zero even with a stale destination.
	a := []int8{1, 2, 0, -1, 0, 0,
		0, 0, 0, -1, 0, 0,
		0, 0, 0, 0, 0, 0,
		1, 2, 0, 0, 0, 0}
	p, err := Pack(a, 4, 6, 2)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.Stats(4)
	if err != nil || s.Groups != 2 || s.Patterns != 2 || s.ActiveRows != 3 || s.IDGroups[1] != 2 ||
		s.DictionaryBytes != 4 || s.IDBytes != 8 || s.MaskBytes != 1 || s.WorkWords != 4 ||
		s.DictionaryAdds != 4 || s.OutputAdds != 4 || s.Multiplications != 8 {
		t.Fatalf("mixed stats %+v err=%v", s, err)
	}
	check(t, p, a, 4, 6, 2)
	clear(a)
	p, err = Pack(a, 4, 6, 2)
	if err != nil {
		t.Fatal(err)
	}
	if p.WorkLen(7) != 0 {
		t.Fatal("empty plan should not need scratch")
	}
	check(t, p, a, 4, 6, 2)
}

func TestWholeRows(t *testing.T) {
	a := []int8{1, 2, 3, 1, 2, 3, 0, 0, 0, 0, 1, 2}
	p, err := Pack(a, 4, 3, 3)
	if err != nil {
		t.Fatal(err)
	}
	s, err := p.Stats(1)
	if err != nil || s.Groups != 1 || s.OutputAdds != 0 || s.Patterns != 2 ||
		s.DictionaryAdds != 3 || s.Multiplications != 3 || s.WorkWords != 2 {
		t.Fatalf("whole row %+v", s)
	}
	check(t, p, a, 4, 3, 3)
}

func TestIDs(t *testing.T) {
	for _, x := range [][2]int{{1, 1}, {255, 1}, {256, 2}, {65535, 2}, {65536, 4}} {
		if idWidth(x[0]) != x[1] {
			t.Fatalf("q=%d bytes=%d", x[0], x[1])
		}
	}
	// A real 4-byte-ID stream, including reserved zero and ID 65536.
	const m = 65537
	a := make([]int8, m*3)
	for r := 0; r < m; r++ {
		a[3*r], a[3*r+1], a[3*r+2] = int8(r), int8(r>>8), int8(r>>16)
	}
	for _, d := range [][2]int{{256, 1}, {257, 2}, {65537, 4}} {
		rows, width := d[0], d[1]
		p, err := Pack(a[:rows*3], rows, 3, 3)
		if err != nil {
			t.Fatal(err)
		}
		stats, err := p.Stats(1)
		if err != nil || stats.IDGroups[width] != 1 || stats.IDBytes != uint64(rows*width) || stats.Patterns != rows-1 {
			t.Fatalf("rows=%d stats=%+v", rows, stats)
		}
		b := []int64{-1, math.MinInt64, 37}
		d := make([]int64, rows)
		if err := p.Mul(d, b, make([]int64, p.WorkLen(1)), 1); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(d, reference(a, b, rows, 3, 1)) {
			t.Fatalf("ID width %d", width)
		}
	}
}

func TestNoAllocation(t *testing.T) {
	const m, k = 5, 6
	a := []int8{1, 0, 0, 0, 0, 0, 1, 0, 0, 1, 1, 0, 0, 0, 0, 0, 1, 1, 0, 0, 0, 0, 0, 0, 0, 0, 1, 1, 0, 0}
	for _, f := range []func([]int8, int, int, int) (*Plan, error){Pack, PackBinary} {
		for _, w := range []int{1, 2, k} {
			p, err := f(a, m, k, w)
			if err != nil {
				t.Fatal(err)
			}
			for _, n := range []int{1, 2, 4, 7} {
				b, dst, work := make([]int64, k*n), make([]int64, m*n), make([]int64, p.WorkLen(n))
				allocs := testing.AllocsPerRun(5, func() { err = p.Mul(dst, b, work, n) })
				if allocs != 0 || err != nil {
					t.Fatalf("allocs=%v err=%v", allocs, err)
				}
			}
		}
	}
}

func TestErrors(t *testing.T) {
	for _, dims := range [][3]int{{0, 2, 1}, {1, 0, 1}, {1, 1, 0}, {1, 3, 1}, {math.MaxInt, 2, 2}} {
		if _, err := Pack([]int8{0, 1}, dims[0], dims[1], dims[2]); err != ErrShape {
			t.Fatal(dims, err)
		}
	}
	if _, err := PackBinary([]int8{1, -1}, 1, 2, 1); err != ErrBinary {
		t.Fatal(err)
	}
	if _, err := PackBits([]byte{0}, 2, 2, 2); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PackBitColumns([]byte{0}, 2, 2, 2); err != ErrShape {
		t.Fatal(err)
	}
	p, err := Pack([]int8{1, 2, 3, 4}, 2, 2, 2)
	if err != nil {
		t.Fatal(err)
	}
	d, b := []int64{-1, -1}, []int64{1, 2}
	if p.WorkLen(0) != -1 || p.WorkLen(math.MaxInt) != -1 ||
		p.Mul(d, b, nil, 1) != ErrWork || p.Mul(d, b, nil, 2) != ErrShape ||
		p.Mul(d[:1], b, nil, 1) != ErrShape || p.Mul(d, b[:1], nil, 1) != ErrShape ||
		d[0] != -1 || d[1] != -1 {
		t.Fatal("invalid buffers were accepted or modified")
	}
}
