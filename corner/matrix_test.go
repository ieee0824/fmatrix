package corner

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func dense(m, n int, events []Entry) []int32 {
	a := make([]int32, m*n)
	for _, x := range events {
		for i := int(x.Row); i < m; i++ {
			for j := int(x.Col); j < n; j++ {
				a[i*n+j] += int32(x.Value)
			}
		}
	}
	return a
}

func direct(a, b []int32, m, k, n int) []int64 {
	c := make([]int64, m*n)
	for i := 0; i < m; i++ {
		for j := 0; j < n; j++ {
			for u := 0; u < k; u++ {
				c[i*n+j] += int64(a[i*k+u]) * int64(b[u*n+j])
			}
		}
	}
	return c
}

func operand(t *testing.T, rows, cols int, e []Entry) (*Matrix, []int32) {
	t.Helper()
	expected := dense(rows, cols, e)
	data := slices.Clone(e)
	a, err := New(rows, cols, data)
	if err != nil {
		t.Fatal(err)
	}
	clear(data)
	m, n := a.Dims()
	if m != rows || n != cols || len(e) != a.Count() || a.Bytes() < 16*int64(a.Count()) {
		t.Fatal("shape or bytes")
	}
	got := make([]int64, len(expected))
	if err := a.Expand(got); err != nil {
		t.Fatal(err)
	}
	for i, x := range expected {
		if int64(x) != got[i] || got[i] > a.Bound() || -got[i] > a.Bound() {
			t.Fatalf("expand %d want %d got %d", i, x, got[i])
		}
	}
	q, err := Pack(expected, m, n)
	if err != nil || !slices.Equal(q.Entries(nil), a.Entries(nil)) {
		t.Fatal("dense representation", err)
	}
	return a, expected
}

func verify(t *testing.T, m, k, n int, e, f []Entry) {
	t.Helper()
	a, x := operand(t, m, k, e)
	b, y := operand(t, k, n, f)
	want := direct(x, y, m, k, n)
	verifySpans(t, a, b, m, k, n, want)
	verifySwitches(t, a, b, m, k, n, want)
	verifyPositions(t, a, b, m, k, n, want)
	verifyStars(t, a, b, m, k, n, want)
	verifyWord(t, a, b, want)
	da, db := make([]int, m), make([]int, n)
	for _, v := range e {
		da[v.Row]++
	}
	for _, v := range f {
		db[v.Col]++
	}
	arows, bcols := uint64(0), uint64(0)
	for _, l := range da {
		for _, r := range db {
			if l >= r {
				arows += uint64(r)
			} else {
				bcols += uint64(l)
			}
		}
	}
	for o, method := range []func(*Matrix, *Matrix) (*Plan, error){Prepare, PrepareRows, PrepareCols} {
		p, err := method(a, b)
		if err != nil {
			t.Fatal(err)
		}
		if pm, pk, pn := p.Dims(); pm != m || pk != k || pn != n {
			t.Fatalf("plan dims %d %d %d", pm, pk, pn)
		}
		c := p.Counts()
		if c.Left != len(e) || c.Right != len(f) {
			t.Fatal("counts")
		}
		expectedRows, expectedCols := arows, bcols
		if o == 1 {
			expectedRows, expectedCols = uint64((m-countZero(da))*len(f)), 0
		}
		if o == 2 {
			expectedRows, expectedCols = 0, uint64((n-countZero(db))*len(e))
		}
		if c.Rows != expectedRows || c.Cols != expectedCols || c.Sources > uint64(len(e)+len(f)) ||
			c.Visits < c.Rows+c.Cols || c.Visits > 0 && c.Visits >= 2*(c.Rows+c.Cols) {
			t.Fatal("counts", o, c, expectedRows, expectedCols)
		}
		if (p.Bytes() > 0) != (len(e) > 0 && len(f) > 0) {
			t.Fatal("bytes", p.Bytes())
		}
		buf := make([]int64, m*n+2)
		for i := range buf {
			buf[i] = int64(i + 4)
		}
		got := buf[1 : len(buf)-1]
		if err := p.Mul(got); err != nil || !slices.Equal(got, want) || buf[0] != 4 || buf[len(buf)-1] != int64(len(buf)+3) {
			t.Fatal("product", o, m, k, n, err, got, want)
		}
		work := make([]int64, 2*n)
		for i := range work {
			work[i] = 77
		}
		seen := 0
		err = p.Visit(work, func(i int, row []int64) error {
			if i != seen || !slices.Equal(row, want[i*n:i*n+n]) {
				t.Fatal("stream", o, i, row)
			}
			seen++
			return nil
		})
		if p.CanVisit() && (err != nil || seen != m) || !p.CanVisit() && (err != ErrStream || seen != 0) {
			t.Fatal("visit", err, seen)
		}
	}
}

func countZero(s []int) int {
	n := 0
	for _, x := range s {
		if x == 0 {
			n++
		}
	}
	return n
}

func support(mask, cols int) []Entry {
	var a []Entry
	for i := 0; mask > 0; i++ {
		if mask&1 != 0 {
			a = append(a, Entry{int32(i / cols), int32(i % cols), int64((i%2*2 - 1) * (i + 1))})
		}
		mask >>= 1
	}
	slices.Reverse(a)
	return a
}

func TestAllSmallSupports(t *testing.T) {
	for a := range 64 {
		for b := range 64 {
			verify(t, 2, 3, 2, support(a, 3), support(b, 2))
			verify(t, 3, 2, 3, support(a, 2), support(b, 3))
		}
	}
}

func TestMixedDegrees(t *testing.T) {
	r := rand.New(rand.NewPCG(265, 194))
	gen := func(m, n int) []Entry {
		var list []Entry
		for i := 0; i < m; i++ {
			u := r.IntN(11)
			for j := 0; j < n; j++ {
				if r.IntN(10) < u {
					v := int64(1 + r.IntN(9))
					if r.IntN(2) == 0 {
						v = -v
					}
					list = append(list, Entry{int32(i), int32(j), v})
				}
			}
		}
		r.Shuffle(len(list), func(i, j int) { list[i], list[j] = list[j], list[i] })
		return list
	}
	for range 240 {
		m, k, n := 1+r.IntN(39), 1+r.IntN(49), 1+r.IntN(33)
		e, f := gen(m, k), gen(n, k)
		for i := range f {
			f[i].Col, f[i].Row = f[i].Row, f[i].Col
		}
		verify(t, m, k, n, e, f)
	}
}

func TestHugeInnerGaps(t *testing.T) {
	const k = math.MaxInt32
	a, err := New(1, k, []Entry{{0, 1, 2}})
	if err != nil {
		t.Fatal(err)
	}
	b, err := New(k, 1, []Entry{{k - 2, 0, -10}, {0, 0, 4}})
	if err != nil {
		t.Fatal(err)
	}
	for _, method := range []func(*Matrix, *Matrix) (*Plan, error){Prepare, PrepareRows, PrepareCols} {
		p, err := method(a, b)
		if err != nil {
			t.Fatal(err)
		}
		var c [1]int64
		if err := p.Mul(c[:]); err != nil || c[0] != 8*(k-1)-40 || p.Bytes() > 2048 {
			t.Fatal(c, err, p.Bytes())
		}
	}
}

func TestSignedWrapInIntermediates(t *testing.T) {
	v := []int32{math.MinInt32, math.MaxInt32}
	a, _ := Pack(v, 2, 1)
	b, _ := Pack(v, 1, 2)
	p, err := Prepare(a, b)
	if err != nil {
		t.Fatal(err)
	}
	got := make([]int64, 4)
	if err := p.Mul(got); err != nil || !slices.Equal(got, direct(v, v, 2, 1, 2)) {
		t.Fatal(err, got)
	}
	c, _ := Pack(v, 1, 2)
	d, _ := Pack(v, 2, 1)
	if _, err := Prepare(c, d); err != ErrRange {
		t.Fatal("missing range check", err)
	}
}

func TestBadInputsAndEarlyStop(t *testing.T) {
	for _, v := range [][]Entry{{{0, 0, 0}}, {{0, 0, 1}, {1, 0, 2}, {0, 0, 1}}, {{-1, 0, 1}}, {{0, -1, 1}}, {{2, 0, 3}}, {{0, 2, 3}}} {
		if _, err := New(2, 2, v); err != ErrEntry {
			t.Fatal(err)
		}
	}
	if _, err := New(0, 1, nil); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := New(2, 2, []Entry{{0, 0, math.MinInt64}}); err != ErrRange {
		t.Fatal(err)
	}
	if _, err := New(2, 2, []Entry{{0, 0, math.MaxInt64}, {1, 1, 1}}); err != ErrRange {
		t.Fatal(err)
	}
	if _, err := Pack(nil, math.MaxInt32, math.MaxInt32); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := Prepare(nil, nil); err != ErrShape {
		t.Fatal(err)
	}
	a, _ := New(2, 3, nil)
	if _, err := Prepare(a, a); err != ErrShape {
		t.Fatal(err)
	}
	if err := a.Expand(make([]int64, 5)); err != ErrShape {
		t.Fatal(err)
	}
	b, _ := New(3, 4, nil)
	p, err := PrepareRows(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if p.Mul(nil) != ErrShape || p.Visit(nil, nil) != ErrShape {
		t.Fatal("destination")
	}
	stop := errors.New("stop")
	cb := func(i int, row []int64) error {
		if i != 0 {
			t.Fatal("did not stop")
		}
		return stop
	}
	if err := p.Visit(make([]int64, 7), cb); err != ErrShape {
		t.Fatal(err)
	}
	if err := p.Visit(make([]int64, 8), cb); err != stop {
		t.Fatal(err)
	}
	if addCount(math.MaxUint64-1, 2) != math.MaxUint64 {
		t.Fatal("counter wrap")
	}
}
