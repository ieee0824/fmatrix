package lowbit

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func requireProduct(t *testing.T, a, b []int8, m, k, n, wa, wb int) {
	t.Helper()
	l, err := PackLeft(a, m, k, wa)
	if err != nil {
		t.Fatal(err)
	}
	r, err := PackRight(b, k, n, wb)
	if err != nil {
		t.Fatal(err)
	}
	x, y := make([]int8, len(a)), make([]int8, len(b))
	if l.Unpack(x) != nil || r.Unpack(y) != nil || !slices.Equal(a, x) || !slices.Equal(b, y) {
		t.Fatal("round trip", m, k, n, wa, wb)
	}
	if h, w, d := l.Dims(); h != m || w != k || d != wa || l.Bytes() != int64((m+7)/8*wa*((k+15)/16*16)+4*m) {
		t.Fatal("left metadata")
	}
	if h, w, d := r.Dims(); h != k || w != n || d != wb || r.Bytes() != int64((n*wb+7)/8*((k+15)/16*16)+4*n) {
		t.Fatal("right metadata")
	}
	c := make([]int32, m*n)
	for i := range c {
		c[i] = math.MinInt32
	}
	if err := l.Mul(c, r); err != nil {
		t.Fatal(err)
	}
	for pos, got := range c {
		var want int64
		for h := range k {
			want += int64(a[pos/n*k+h]) * int64(b[h*n+pos%n])
		}
		if want != int64(got) {
			t.Fatalf("%dx%dx%d w%d/w%d out[%d] = %d, want %d", m, k, n, wa, wb, pos, got, want)
		}
	}
	if n == 1 {
		d := make([]int32, m)
		if err := l.MulVec(d, b); err != nil || !slices.Equal(c, d) {
			t.Fatal("vector", wa, wb, err)
		}
	}
}

func TestSignedWidths(t *testing.T) {
	rng := rand.New(rand.NewPCG(194, 63678))
	draw := func(count, w int) []int8 {
		v := make([]int8, count)
		for i := range v {
			v[i] = int8(rng.IntN(1<<w) - (1 << (w - 1)))
		}
		return v
	}
	for _, wa := range []int{1, 2, 4, 8} {
		for _, wb := range []int{1, 2, 4, 8} {
			for trial, k := range []int{1, 3, 15, 16, 17, 31, 32, 33, 47, 48, 63, 64, 65, 95, 96, 97, 127, 128, 129, 291, 512, 1024, 1280, 2049, 4096} {
				m, n := 1+rng.IntN(29), 1+rng.IntN(11)
				if trial%3 == 0 {
					n = 1
				}
				if trial%5 == 0 {
					m = 8
				}
				requireProduct(t, draw(m*k, wa), draw(k*n, wb), m, k, n, wa, wb)
			}
		}
	}
}

func TestAllNibbles(t *testing.T) {
	// Each possible (high,low) pair against every possible input
	// byte, then against every other (high,low) pair.
	a, b, c := make([]int8, 512), make([]int8, 256), make([]int8, 512)
	for i := range 256 {
		h, l := int8(i/16-8), int8(i%16-8)
		pos := (i/4)*8 + i%4
		a[pos], a[pos+4] = h, l
		b[i] = int8(i - 128)
		c[2*i], c[2*i+1] = h, l
	}
	requireProduct(t, a, b, len(a), 1, len(b), 4, 8)
	requireProduct(t, a, c, len(a), 1, len(c), 4, 4)
}

func TestWrappedPrefixes(t *testing.T) {
	// Two different extremes. At 2^18 products of (-128)*(-128),
	// the full packed dot wraps to zero. The answer is nonzero.
	const k = 1 << 18
	a, x, y := make([]int8, 8*k), make([]int8, k), make([]int8, k*2)
	for i := range a {
		a[i] = -8
	}
	for i := range x {
		x[i] = -128
	}
	for i := range y {
		y[i] = -8
	}
	requireProduct(t, a, x, 8, k, 1, 4, 8)
	requireProduct(t, a, y, 8, k, 2, 4, 4)
	for i := range x {
		x[i] = 127
	}
	for i := range a {
		a[i] = 7
	}
	requireProduct(t, a, x, 8, k, 1, 4, 8)
}

func TestRangeGuard(t *testing.T) {
	for _, wa := range []int{1, 2, 4, 8} {
		for _, wb := range []int{1, 2, 4, 8} {
			if wa+wb == 2 {
				continue
			}
			count := 1 + int(math.MaxInt32>>uint(wa+wb-2))
			a := &Left{m: 1, k: count, width: wa}
			b := &Right{n: 1, k: count, width: wb}
			dst := []int32{113}
			if a.Mul(dst, b) != ErrRange || dst[0] != 113 {
				t.Fatal(wa, wb, count)
			}
			if wb == 8 && (a.MulVec(dst, make([]int8, count)) != ErrRange || dst[0] != 113) {
				t.Fatal("vector range")
			}
		}
	}
}

func TestReject(t *testing.T) {
	var zero Left
	var right Right
	if zero.Mul(nil, &right) != ErrShape || zero.MulVec(nil, nil) != ErrShape || zero.Unpack(nil) != ErrShape || right.Unpack(nil) != ErrShape {
		t.Fatal("zero value")
	}
	one := []int8{1}
	for _, w := range []int{-8, 0, 3, 5, 6, 7, 9, 64} {
		if _, err := PackLeft(one, 1, 1, w); err != ErrWidth {
			t.Fatal(w)
		}
		if _, err := PackRight(one, 1, 1, w); err != ErrWidth {
			t.Fatal(w)
		}
	}
	for _, w := range []int{1, 2, 4} {
		for _, z := range []int8{int8(1 << (w - 1)), int8(-1 - (1 << (w - 1)))} {
			bad := []int8{0, z}
			if _, err := PackLeft(bad, 2, 1, w); err != ErrValue {
				t.Fatal(w, z)
			}
			if _, err := PackRight(bad, 1, 2, w); err != ErrValue {
				t.Fatal(w, z)
			}
		}
	}
	for _, shape := range [][2]int{{1, 0}, {0, 0}, {-1, -1}, {1, 2}, {math.MaxInt32, 2}} {
		if _, err := PackLeft(one, shape[0], shape[1], 4); err != ErrShape {
			t.Fatal(shape)
		}
		if _, err := PackRight(one, shape[0], shape[1], 4); err != ErrShape {
			t.Fatal(shape)
		}
	}
	a, _ := PackLeft(one, 1, 1, 4)
	b, _ := PackRight(one, 1, 1, 4)
	d, _ := PackRight([]int8{1, 1}, 2, 1, 4)
	if a.Mul(nil, b) != ErrShape || a.Mul([]int32{0}, d) != ErrShape || a.MulVec([]int32{0}, nil) != ErrShape || a.Unpack(nil) != ErrShape || b.Unpack(nil) != ErrShape {
		t.Fatal("shape guard")
	}
}

func TestNoAllocations(t *testing.T) {
	for _, k := range []int{63, 64, 1280} {
		const m = 19
		l, _ := PackLeft(make([]int8, m*k), m, k, 4)
		x, c := make([]int8, k), make([]int32, m)
		r, _ := PackRight(x, k, 1, 8)
		if testing.AllocsPerRun(5, func() { l.MulVec(c, x); l.Mul(c, r) }) != 0 {
			t.Fatal("allocation", k)
		}
	}
}
