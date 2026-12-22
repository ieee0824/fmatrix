package lowbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func tileFixture(t testing.TB, m, k, n, w int) (*TileLeft, *TileRight, []int8, []int32) {
	t.Helper()
	rng := rand.New(rand.NewPCG(72108, uint64(m+733*k+n)))
	x, y := make([]int8, m*k), make([]int8, k*n)
	for i := range x {
		x[i] = int8(rng.Uint32()) >> uint(8-w)
	}
	for j := range y {
		y[j] = int8(rng.Uint32())
	}
	// Include the large product of the two negative extrema.
	for j := range k {
		x[j] = -1 << uint(w-1)
		y[j*n] = -128
	}
	a, err := PackTileLeft(x, m, k, w)
	if err != nil {
		t.Fatal(err)
	}
	b, err := PackTileRight(y, k, n)
	if err != nil {
		t.Fatal(err)
	}
	want := make([]int32, m*n)
	for i := range m {
		for j := range n {
			var s int64
			for h, v := range x[i*k : i*k+k] {
				s += int64(v) * int64(y[h*n+j])
			}
			want[i*n+j] = int32(s)
		}
	}
	return a, b, y, want
}

func testTileProduct(t testing.TB, a *TileLeft, b *TileRight, raw []int8, want []int32) {
	t.Helper()
	m, k, w := a.Dims()
	kk, n := b.Dims()
	p := int64((k + 7) &^ 7)
	if k != kk || a.Bytes() != int64((m+7)/8*w)*p || b.Bytes() != int64((n+1)&^1)*(p+4) {
		t.Fatal("sizes")
	}
	work, err := NewTileWorkspace(k, n)
	if err != nil || work.Bytes() != b.Bytes() {
		t.Fatal("work size", err)
	}
	all := make([]int32, m*n+2)
	all[0], all[len(all)-1] = 719, -161
	out := all[1 : len(all)-1]
	for j := 0; j < 5; j++ {
		for i := range out {
			out[i] = -123456789
		}
		var err error
		switch j {
		case 0:
			err = a.Mul(out, b)
		case 1:
			a.mul(out, b, 0)
		case 2:
			a.mul(out, b, 1<<20)
		case 3:
			tmp := make([]int8, k*n)
			for i := range tmp {
				tmp[i] = -1
			}
			if e := a.MulFresh(out, tmp, work); e != nil {
				t.Fatal(e)
			}
			err = a.MulFresh(out, raw, work)
		case 4:
			// Test fallback even on an I8MM-capable host.
			for i := 0; i < m; i += 8 {
				for q := 0; q < n; q += 8 {
					cols := (min(8, n-q) + 1) &^ 1
					var c [64]int32
					a.portableTile(c[:], a.data[i/8*a.width*a.pitch:], b.data[q*b.pitch:], b.sum[q:q+cols], 1, cols)
					for r := range min(8, m-i) {
						pos := (i+r)*n + q
						copy(out[pos:pos+min(8, n-q)], c[r*cols:r*cols+min(8, n-q)])
					}
				}
			}
		}
		if err != nil || all[0] != 719 || all[len(all)-1] != -161 {
			t.Fatal("guard", err, j)
		}
		for i, v := range out {
			if v != want[i] {
				t.Fatalf("m=%d k=%d n=%d width=%d scaled=%t path=%d row=%d col=%d got=%d want=%d", m, k, n, w, a.scaled, j, i/n, i%n, v, want[i])
			}
		}
	}
}

func TestTileProducts(t *testing.T) {
	for _, w := range []int{4, 8} {
		for _, m := range []int{1, 7, 8, 10, 16, 33} {
			for _, k := range []int{1, 7, 8, 9, 16, 61, 128, 133} {
				for n := 1; n <= 18; n++ {
					a, b, y, want := tileFixture(t, m, k, n, w)
					testTileProduct(t, a, b, y, want)
				}
			}
		}
	}
}

func TestTileRangeAndShape(t *testing.T) {
	for _, w := range []int{4, 8} {
		// Largest k allowed by the absolute int32 bound.
		maxK := (1 << uint(25-w)) - 1
		a, b, y, want := tileFixture(t, 8, maxK, 2, w)
		testTileProduct(t, a, b, y, want)
		if want[0] != (int32(maxK) << (w + 6)) {
			t.Fatal("extreme value")
		}
		a.k++
		b.k++
		tmp := slices.Clone(want)
		if err := a.Mul(tmp, b); err != ErrRange || !slices.Equal(tmp, want) {
			t.Fatal(err)
		}
	}
	for _, d := range [][2]int{{0, 1}, {1, 0}, {-1, 6}, {1 << 30, 1}, {1, 1 << 30}} {
		if _, err := NewTileWorkspace(d[0], d[1]); err != ErrShape {
			t.Fatal(d)
		}
	}
	if _, err := PackTileLeft([]int8{1}, 1, 1, 2); err != ErrWidth {
		t.Fatal(err)
	}
	for _, v := range []int8{-9, 8} {
		if _, err := PackTileLeft([]int8{v}, 1, 1, 4); err != ErrValue {
			t.Fatal(err)
		}
	}
	if _, err := PackTileRight(nil, 1, 1); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PackTileLeft(nil, 1, 1, 8); err != ErrShape {
		t.Fatal(err)
	}
	a, b, y, want := tileFixture(t, 8, 64, 9, 4)
	short := make([]int32, len(want)-1)
	if a.Mul(short, b) != ErrShape || a.Mul(want, nil) != ErrShape || a.MulFresh(want, y, nil) != ErrWorkspace {
		t.Fatal("shape")
	}
	work, _ := NewTileWorkspace(64, 9)
	if a.MulFresh(want, y[1:], work) != ErrShape {
		t.Fatal("bad input")
	}
	if testing.AllocsPerRun(8, func() {
		if a.Mul(want, b) != nil || a.MulFresh(want, y, work) != nil {
			panic("error")
		}
	}) != 0 {
		t.Fatal("allocating")
	}
}

func TestTileRightTranspose(t *testing.T) {
	rng := rand.New(rand.NewPCG(5555, 815))
	for _, n := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 14, 16, 20, 24, 32, 49} {
		for _, k := range []int{1, 7, 8, 9, 15, 16, 19, 31, 32, 61, 63, 64, 65, 4096} {
			b := make([]int8, k*n)
			for i := range b {
				b[i] = int8(rng.Uint32())
			}
			p, err := PackTileRight(b, k, n)
			if err != nil {
				t.Fatal(err)
			}
			for _, needSum := range []bool{true, false, true} {
				p.fill(b, needSum)
				for j := range (n + 1) &^ 1 {
					base := j &^ 7
					cols := (min(8, n-base) + 1) &^ 1
					var s int32
					for i := range p.pitch {
						var v int8
						if j < n && i < k {
							v = b[i*n+j]
						}
						x := p.data[base*p.pitch+(i&^7)*cols+(j-base)*8+i%8]
						if x != v {
							t.Fatalf("%dx%d [%d,%d] got %d want %d", k, n, i, j, x, v)
						}
						s += int32(v)
					}
					if !needSum {
						s = 0
					}
					if p.sum[j] != s {
						t.Fatalf("%dx%d [%d] sum got %d want %d", k, n, j, p.sum[j], s)
					}
				}
				for i := range b {
					b[i] = -b[i]
				}
			}
		}
	}
}
