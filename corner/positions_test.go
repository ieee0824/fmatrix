package corner

import (
	"errors"
	"math"
	"slices"
	"testing"
)

func verifyPositions(t *testing.T, a, b *Matrix, m, k, n int, want []int64) {
	t.Helper()
	p, err := PreparePositions(a, b)
	if err != nil {
		t.Fatal(err)
	}
	if h, l, w := p.Dims(); h != m || l != k || w != n {
		t.Fatal("wrong dimensions")
	}
	d := 0
	if a.Count() > 0 {
		for i, v := range b.data {
			if i == 0 || b.data[i-1].Row != v.Row {
				d++
			}
		}
	}
	if p.WorkLen() != d || (p.Bytes() == 0) != (d == 0) {
		t.Fatal("position storage", d, p.WorkLen())
	}
	out := make([]int64, m*n+2)
	work := make([]int64, d+n+2)
	for i := range out {
		out[i] = 13
	}
	for i := range work {
		work[i] = -71
	}
	if err := p.Mul(out[1:m*n+1], work[1:d+1]); err != nil || out[0] != 13 || out[m*n+1] != 13 || work[0] != -71 ||
		work[d+1] != -71 || !slices.Equal(out[1:m*n+1], want) {
		t.Fatal("position product", err, out, want)
	}
	seen := 0
	err = p.Visit(work[1:1+n+d], func(i int, row []int64) error {
		if i != seen || cap(row) != n || !slices.Equal(row, want[i*n:i*n+n]) {
			t.Fatal("stream", i)
		}
		seen++
		return nil
	})
	if err != nil || seen != m || work[0] != -71 || work[1+n+d] != -71 {
		t.Fatal("position visit", err, seen)
	}
}

func TestPositionBounds(t *testing.T) {
	const k = math.MaxInt32
	a, _ := New(2, k, []Entry{{0, 7, 2}, {1, 3, -3}, {1, k - 1, 5}})
	b, _ := New(k, 2, []Entry{{1, 0, -2}, {1, 1, 1}, {k - 1, 1, 3}})
	want := []int64{-4 * (k - 7), -2*(k-7) + 6, -4*(k-7) + 6*(k-3) - 10, -2*(k-7) + 6 + 3*(k-3) - 5 + 6}
	verifyPositions(t, a, b, 2, k, 2, want)
	p, _ := PreparePositions(a, b)
	dst, w := make([]int64, 4), make([]int64, 4)
	if testing.AllocsPerRun(20, func() {
		if p.Mul(dst, w) != nil {
			panic("Mul")
		}
	}) != 0 || p.Bytes() > 2048 {
		t.Fatal("allocation")
	}
	stop := errors.New("stop")
	fn := func(int, []int64) error { return stop }
	if p.Mul(nil, w) != ErrShape || p.Mul(dst, w[:1]) != ErrShape || p.Visit(w[:3], fn) != ErrShape ||
		p.Visit(w, nil) != ErrShape || p.Visit(w, fn) != stop {
		t.Fatal("shape validation")
	}
	x := []int32{math.MinInt32, math.MaxInt32}
	a, _ = Pack(x, 2, 1)
	b, _ = Pack(x, 1, 2)
	verifyPositions(t, a, b, 2, 1, 2, direct(x, x, 2, 1, 2))
	if _, err := PreparePositions(b, a); err != ErrRange {
		t.Fatal(err)
	}
	if _, err := PreparePositions(nil, a); err != ErrShape {
		t.Fatal(err)
	}
}

func TestUnitPositionStorage(t *testing.T) {
	const m, k, n = 7, 23, 5
	x := []Entry{{0, 2, 1}, {3, 0, 1}, {6, 22, 1}}
	y := []Entry{{0, 4, 1}, {4, 2, 1}, {4, 1, 1}}
	a := mustPoint(t, m, k, x)
	b := mustPoint(t, k, n, y)
	verifyPositions(t, a, b, m, k, n, direct(dense(m, k, x), dense(k, n, y), m, k, n))
	p, err := PreparePositions(a, b)
	if err != nil || p.Bytes() != 8*m+4*n+4*2 || p.WorkLen() != 2 {
		t.Fatal(err, p)
	}
	// Detect an extra unit in one row so that it is not overwritten.
	x = append(x, Entry{0, 11, 1})
	a = mustPoint(t, m, k, x)
	verifyPositions(t, a, b, m, k, n, direct(dense(m, k, x), dense(k, n, y), m, k, n))
}
