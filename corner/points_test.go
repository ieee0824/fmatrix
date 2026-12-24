package corner

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPointSteps(t *testing.T) {
	r := rand.New(rand.NewPCG(387, 792))
	for range 250 {
		m, k, n := 1+r.IntN(40), 1+r.IntN(24), 1+r.IntN(51)
		var left, right []Entry
		for i := range m {
			if v := r.IntN(7) - 3; v != 0 {
				left = append(left, Entry{int32(i), int32(r.IntN(k)), int64(v)})
			}
		}
		for j := range n {
			if v := r.IntN(7) - 3; v != 0 {
				right = append(right, Entry{int32(r.IntN(k)), int32(j), int64(v)})
			}
		}
		a, x := operand(t, m, k, left)
		b, y := operand(t, k, n, right)
		want := direct(x, y, m, k, n)
		p, err := PreparePoints(a, b)
		if err != nil {
			t.Fatal(err)
		}
		if h, l, w := p.Dims(); h != m || l != k || w != n || p.Bytes() <= 0 {
			t.Fatal("point shape")
		}
		dst := make([]int64, m*n+2)
		for i := range dst {
			dst[i] = -1
		}
		if err := p.Mul(dst[1 : 1+m*n]); err != nil || !slices.Equal(want, dst[1:1+m*n]) || dst[0] != -1 || dst[m*n+1] != -1 {
			t.Fatal("point product", err)
		}
		buf := make([]int64, n+1)
		buf[n] = 3
		seen := 0
		if err := p.Visit(buf, func(i int, row []int64) error {
			if i != seen || cap(row) != n || !slices.Equal(want[i*n:i*n+n], row) {
				t.Fatal("point stream", i)
			}
			seen++
			return nil
		}); err != nil || seen != m || buf[n] != 3 {
			t.Fatal("point visit", err)
		}
	}
}

func TestPointBounds(t *testing.T) {
	wide, _ := New(2, 2, []Entry{{0, 0, 1}, {0, 1, 2}})
	tall, _ := New(2, 2, []Entry{{0, 1, 1}, {1, 1, 2}})
	eye, _ := New(2, 2, []Entry{{0, 0, 1}, {1, 1, 1}})
	for _, ab := range [][2]*Matrix{{wide, eye}, {eye, tall}} {
		if _, err := PreparePoints(ab[0], ab[1]); err != ErrMultiple {
			t.Fatal(err)
		}
	}
	if _, err := PreparePoints(nil, tall); err != ErrShape {
		t.Fatal(err)
	}
	large, _ := New(2, 2, []Entry{{0, 0, math.MaxInt64}})
	if _, err := PreparePoints(large, eye); err != ErrRange {
		t.Fatal(err)
	}
	const k = math.MaxInt32
	a, _ := New(2, k, []Entry{{0, 0, 1 << 31}, {1, k - 1, -1}})
	b, _ := New(k, 1, []Entry{{0, 0, -1}})
	p, err := PreparePoints(a, b)
	if err != nil {
		t.Fatal(err)
	}
	var dst [2]int64
	if testing.AllocsPerRun(10, func() {
		if p.Mul(dst[:]) != nil {
			panic("Mul")
		}
	}) != 0 ||
		dst != [2]int64{-(1 << 31) * k, -(1<<31)*k + 1} {
		t.Fatal(dst)
	}
	stop := errors.New("stop")
	fn := func(int, []int64) error { return stop }
	if p.Mul(dst[:1]) != ErrShape || p.Visit(nil, fn) != ErrShape || p.Visit(dst[:], nil) != ErrShape || p.Visit(dst[:], fn) != stop {
		t.Fatal("point errors")
	}
}

func TestUnitPoints(t *testing.T) {
	const m, k, n = 5, 8, 7
	e := []Entry{{0, 3, 1}, {2, 0, 1}, {4, 7, 1}}
	f := []Entry{{0, 1, 1}, {1, 0, 1}, {7, 5, 1}, {1, 6, 1}}
	a, b := mustPoint(t, m, k, e), mustPoint(t, k, n, f)
	want := direct(dense(m, k, e), dense(k, n, f), m, k, n)
	p, err := PreparePoints(a, b)
	if err != nil || p.Bytes() != 4*(m+n) {
		t.Fatal(err, p)
	}
	got := make([]int64, m*n)
	if p.Mul(got) != nil || !slices.Equal(got, want) {
		t.Fatal(got, want)
	}
	if err := p.Visit(got[:n], func(i int, row []int64) error {
		if !slices.Equal(row, want[i*n:i*n+n]) {
			t.Fatal(i)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := PreparePoints(mustPoint(t, m, k, append(e, Entry{0, 0, 1})), b); err != ErrMultiple {
		t.Fatal(err)
	}
	if _, err := PreparePoints(a, mustPoint(t, k, n, append(f, Entry{7, 1, 1}))); err != ErrMultiple {
		t.Fatal(err)
	}
}

func mustPoint(t *testing.T, m, n int, list []Entry) *Matrix {
	t.Helper()
	a, err := New(m, n, list)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestUnitSteps(t *testing.T) {
	const k = 11
	u := []int32{k, 1, 0, 4, k, 2}
	v := []int32{2, k, 7, 0}
	p, err := PrepareUnitSteps(u, v, k)
	if err != nil || p.Bytes() != 4*int64(len(u)+len(v)) {
		t.Fatal(p, err)
	}
	x := []Entry{{1, 1, 1}, {2, 0, 1}, {3, 4, 1}, {5, 2, 1}}
	y := []Entry{{2, 0, 1}, {7, 2, 1}, {0, 3, 1}}
	m, n := len(u), len(v)
	want := direct(dense(m, k, x), dense(k, n, y), m, k, n)
	clear(u)
	clear(v)
	got := make([]int64, len(want))
	if p.Mul(got) != nil || !slices.Equal(want, got) {
		t.Fatal(got, want)
	}
	if _, err := PrepareUnitSteps(nil, v, k); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PrepareUnitSteps(u, v, 0); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PrepareUnitSteps([]int32{-1}, v, k); err != ErrEntry {
		t.Fatal(err)
	}
	if _, err := PrepareUnitSteps(u, []int32{k + 1}, k); err != ErrEntry {
		t.Fatal(err)
	}
	big := make([]int32, 65537)
	if _, err := PrepareUnitSteps(big, big, math.MaxInt32); err != ErrRange {
		t.Fatal(err)
	}
	for i := range big {
		big[i] = math.MaxInt32
	}
	if _, err := PrepareUnitSteps(big, big, math.MaxInt32); err != nil {
		t.Fatal(err)
	}
}
