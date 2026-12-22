//go:build benchcontrol

package lowbit

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestExtractedControls(t *testing.T) {
	rng := rand.New(rand.NewPCG(8161, 1994))
	for _, k := range []int{1, 15, 16, 17, 63, 64, 127, 128, 129, 1899, 4096, 131071} {
		for _, n := range []int{1, 3, 5} {
			m := 24
			if k > 4096 {
				m = 8
			}
			a, b := make([]int8, m*k), make([]int8, k*n)
			for i := range a {
				a[i] = int8(rng.IntN(16) - 8)
				if i < k || k > 4096 {
					a[i] = -8
				}
			}
			for i := range b {
				b[i] = int8(rng.Uint32())
				if i%n == 0 {
					b[i] = -128
				}
			}
			l, _ := PackLeft(a, m, k, 4)
			p, err := l.Conventional()
			if err != nil {
				t.Fatal(err)
			}
			x, _ := PackRight(b, k, n, 8)
			all := make([]int32, m*n+2)
			all[0], all[1+m*n] = 271, -327
			got, want := all[1:m*n+1], make([]int32, m*n)
			for i := range want {
				for t := range k {
					want[i] += int32(a[i/n*k+t]) * int32(b[t*n+i%n])
				}
			}
			if n == 1 {
				if err := l.MulScalarTail(got, b); err != nil || !slices.Equal(got, want) {
					t.Fatal("scalar tail", k, err)
				}
			}
			work := make([]int8, p.WorkBytes()+2)
			work[0], work[len(work)-1] = 57, -39
			for mode, run := range []func() error{
				func() error { return p.Mul(got, x, false) },
				func() error { return p.Mul(got, x, true) },
				func() error { return p.ExpandMul(got, x, work[1:len(work)-1]) },
			} {
				clear(got)
				if err := run(); err != nil || !slices.Equal(got, want) {
					t.Fatal("control", k, n, mode, err)
				}
				if all[0] != 271 || all[1+m*n] != -327 || work[0] != 57 || work[len(work)-1] != -39 {
					t.Fatal("guard", k, n, mode)
				}
			}
		}
	}
	if _, err := (&Left{m: 8, k: 131072, width: 4}).Conventional(); err != ErrRange {
		t.Fatal("overflow guard")
	}
}

func TestScaledConventional(t *testing.T) {
	rng := rand.New(rand.NewPCG(630, 782))
	const m = 24
	for _, k := range []int{16, 32, 48, 128, 1280, 4096, 4480, 8192} {
		a, x := make([]int8, m*k), make([]int8, k)
		for i := range a {
			a[i] = int8(rng.IntN(16) - 8)
		}
		for i := range x {
			x[i] = int8(rng.Uint32())
		}
		l, _ := PackLeft(a, m, k, 4)
		e, err := l.Conventional()
		if err != nil {
			t.Fatal(err)
		}
		for _, g := range []int{16, 32, 64, 128, 512, k} {
			if g > k {
				continue
			}
			groups := 1 + (k-1)/g
			alpha := make([]float32, m*groups)
			for i := range alpha {
				alpha[i] = rng.Float32()
			}
			s, _ := l.WithScales(g, alpha)
			control, err := e.WithScales(g, alpha)
			if err != nil || control.Bytes() != e.Bytes()+int64(len(alpha)*4) {
				t.Fatal("control", err)
			}
			got := make([]float32, m)
			want := make([]float32, m)
			sums := make([]int32, groups)
			if err := s.MulVecSplit(want, x, sums); err != nil {
				t.Fatal(err)
			}
			if err := s.MulVec(got, x, nil, sums); err != nil || !slices.Equal(want, got) {
				t.Fatal("different group order", k, g, err)
			}
			clear(got)
			if err := control.MulVec(got, x); err != nil || !slices.Equal(want, got) {
				t.Fatal("control", k, g, err, want, got)
			}
			if control.FixedConversion(got, x) != nil || !slices.Equal(want, got) {
				t.Fatal("fixed point conversion", k, g)
			}
			quad, err := control.Quad()
			if err != nil || quad.MulVec(got, x) != nil || !slices.Equal(got, want) {
				t.Fatal("quad control", k, g, err)
			}
			if testing.AllocsPerRun(2, func() { control.MulVec(got, x); s.MulVecSplit(got, x, sums) }) != 0 {
				t.Fatal("allocation")
			}
		}
	}
}

func TestScaledTiles(t *testing.T) {
	for _, m := range []int{7, 8, 17} {
		for _, k := range []int{3, 8, 127, 128, 129, 512} {
			for n := 1; n < 19; n++ {
				a, b, y, want := tileFixture(t, m, k, n, 4)
				c, err := a.ConventionalTile()
				if err != nil {
					t.Fatal(err)
				}
				testTileProduct(t, c, b, y, want)
			}
		}
	}
	a, b, y, want := tileFixture(t, 8, 131071, 2, 4)
	c, err := a.ConventionalTile()
	if err != nil {
		t.Fatal(err)
	}
	testTileProduct(t, c, b, y, want)
	c.k++
	b.k++
	if c.Mul(want, b) != ErrRange {
		t.Fatal("scaled dot must fit")
	}
}

func TestMixedSegmentDots(t *testing.T) {
	for _, shape := range [][2]int{{7, 123}, {8, 16}, {16, 1280}, {24, 4096}, {16, 4480}, {8, 1 << 17}, {8, (1 << 17) + 16}, {8, 1 << 19}} {
		m, k := shape[0], shape[1]
		rng := rand.New(rand.NewPCG(421, 394))
		var codes []Segment
		for start := 0; start < ((m+7)/8)*k; {
			w := 16 << rng.IntN(7)
			if k >= 1<<17 {
				w = 1 << 19
			}
			s := Segment{Width: w}
			for i := range s.Scale {
				s.Scale[i] = float32(i+3) / 41
			}
			codes = append(codes, s)
			start += min(w, k-start%k)
		}
		a := make([]int8, m*k)
		x := make([]int8, k)
		for i := range a {
			a[i] = int8(rng.IntN(15) - 7)
			if k >= 1<<17 {
				a[i] = -7
			}
		}
		for i := range x {
			x[i] = int8(rng.Uint32())
			if k >= 1<<17 {
				x[i] = -128
			}
		}
		op, err := PackSegments(a, m, k, codes)
		if err != nil {
			t.Fatal(err)
		}
		dst, ref := make([]float32, m), make([]float32, m)
		if op.MulVec(ref, x) != nil {
			t.Fatal("ref")
		}
		for _, limit := range []int{0, 16, 32, 48, 64, 128, 256, 1 << 17} {
			if err := op.MulShort(dst, x, limit); err != nil || !slices.Equal(dst, ref) {
				t.Fatal(m, k, limit, err)
			}
		}
		if op.MulShort(dst[:m-1], x, 16) != ErrShape || op.MulShort(dst, x, -1) != ErrRange || op.MulShort(dst, x, 1<<18) != ErrRange {
			t.Fatal("invalid length")
		}
	}
}

func TestLiteralRanks(t *testing.T) {
	everyLiteralMask(t, func(d *indexCursor, out []int8) { d.decodeControl(out, true) })
	for _, word := range []bool{false, true} {
		everyLiteralMask(t, func(d *indexCursor, out []int8) { d.decodeRanks(out, word) })
	}
}

func TestWordScanRanks(t *testing.T) {
	const factor uint32 = 0xfbfcfdff
	for mask := range 1 << 16 {
		var z, r [16]byte
		for i := range z {
			if mask&(1<<i) != 0 {
				z[i] = 255
			}
		}
		for i := 0; i < 16; i += 4 {
			u := uint32(z[i]) | uint32(z[i+1])<<8 | uint32(z[i+2])<<16 | uint32(z[i+3])<<24
			v := factor * u
			for j := range 4 {
				r[i+j] = byte(v >> (8 * j))
			}
		}
		for _, width := range []int{4, 8} {
			prev := r
			for i := width; i < 16; i++ {
				r[i] += prev[4*(i/4)-width+3]
			}
		}
		var seen byte
		for i, v := range z {
			index := (128 | v) + r[i]
			if v == 255 {
				if index != seen {
					t.Fatalf("mask %x lane %d rank %d, want %d", mask, i, index, seen)
				}
				seen++
			} else if index < 16 {
				t.Fatal("direct code was overwritten")
			}
			if r[i] != seen {
				t.Fatal("wrong prefix")
			}
		}
	}
}
