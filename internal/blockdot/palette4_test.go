//go:build chainbench || armprobe

package blockdot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate every pivot for a row section. Unlike the implementation,
// this does not use its mode or the monotonicity of the per-value cost.
func palOracleCost(row []int8) int {
	counts := map[int8]int{}
	for _, v := range row {
		counts[v]++
	}
	if counts[0] == len(row) {
		return 0
	}
	best := min(len(row), 2*(len(row)-counts[0]))
	for base := range counts {
		cost := 0
		for x, n := range counts {
			if x == base {
				continue
			}
			cost += min(n, (len(row)+7)/8)
			if len(counts) != 2 || base < -1 || base > 1 || x < -1 || x > 1 {
				cost += 2
			}
		}
		best = min(best, cost)
	}
	return best
}

func TestPalette4MinBytes(t *testing.T) {
	var q palBuilder
	check := func(row []int8) {
		tag, syms, body := q.choose(row)
		g := int(tag >> 8)
		got := body
		if g < palUnit {
			got += 2 * g
		}
		if want := palOracleCost(row); got != want {
			t.Fatalf("size=%d, want %d, tag=%#x row=%v", got, want, tag, row)
		}
		for _, v := range syms {
			q.hist[v] = 0
		}
	}
	alphabet := [...]int8{-128, -1, 0, 1, 127}
	for k, count := 1, len(alphabet); k <= 7; k, count = k+1, count*len(alphabet) {
		row := make([]int8, k)
		for code := range count {
			n := code
			for i := range row {
				row[i] = alphabet[n%len(alphabet)]
				n /= len(alphabet)
			}
			check(row)
		}
	}
	rng := rand.New(rand.NewPCG(828, 945))
	for trial := range 768 {
		row := make([]int8, 1+trial%256)
		for i := range row {
			switch trial % 3 {
			case 0:
				row[i] = int8(rng.Uint32())
			case 1:
				row[i] = alphabet[rng.IntN(len(alphabet))]
			case 2:
				if rng.IntN(96) == 0 {
					row[i] = int8(rng.Uint32())
				}
			}
		}
		check(row)
	}
}

// Use full-width operands for the reference, including the 255-wide
// difference between +127 and -128 in the palette representation.
func palDense(a, b []int8, m, k int) []int32 {
	result := make([]int32, 4*m)
	for i := range m {
		var s [4]int64
		for j, v := range a[i*k : (i+1)*k] {
			if v != 0 {
				for col := range 4 {
					s[col] += int64(v) * int64(b[4*j+col])
				}
			}
		}
		for col, x := range s {
			if int64(int32(x)) != x {
				panic("reference exceeded int32")
			}
			result[4*i+col] = int32(x)
		}
	}
	return result
}

func checkPalette4(t *testing.T, a, b []int8, m, k int, want []int32) *Palette4 {
	t.Helper()
	p, err := PackPalette4(a, m, k)
	if err != nil {
		t.Fatal(m, k, err)
	}
	if p.Bytes() > m*k || p.WorkLen4() > 512 || cap(p.flags) != len(p.flags) ||
		cap(p.code) != len(p.code) || cap(p.data) != len(p.data) || cap(p.raw) != len(p.raw) {
		t.Fatal("size", m, k, p.Bytes(), p.WorkLen4())
	}
	w := make([]uint32, p.WorkLen4()+2)
	dst := make([]int32, 4*m+2)
	for i := range w {
		w[i] = 0xfedcba98
	}
	dst[0], dst[len(dst)-1] = 739, 715
	for i, v := range want {
		dst[i+1] = ^v
	}
	if err := p.Mul4(dst[1:len(dst)-1], b, w[1:len(w)-1]); err != nil {
		t.Fatal(m, k, err)
	}
	if dst[0] != 739 || dst[len(dst)-1] != 715 || w[0] != 0xfedcba98 || w[len(w)-1] != 0xfedcba98 {
		t.Fatal("guard", m, k)
	}
	if !slices.Equal(dst[1:len(dst)-1], want) {
		for i, y := range want {
			if dst[1+i] != y {
				t.Fatalf("m=%d k=%d index=%d got %d want %d", m, k, i, dst[1+i], y)
			}
		}
		t.Fatal("output length")
	}
	for i, v := range want {
		dst[i+1] = ^v
	}
	if p.MulDirect4(dst[1:len(dst)-1], b) != nil || !slices.Equal(dst[1:len(dst)-1], want) ||
		dst[0] != 739 || dst[len(dst)-1] != 715 {
		t.Fatal("direct output or guard", m, k)
	}
	return p
}

func TestPalette4FullRange(t *testing.T) {
	rng := rand.New(rand.NewPCG(44873, 284))
	const m = 13
	for _, k := range []int{1, 2, 7, 8, 9, 13, 16, 31, 32, 33, 51, 65, 127, 128, 233, 255, 256, 257, 258, 309, 511, 512, 513, 811, 8191, 8192, 16387, 65535, 65536, 65537, 131071} {
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for j := range k {
			b[4*j], b[4*j+1], b[4*j+2], b[4*j+3] = -128, 127, int8(rng.Uint32()), int8(j)
			a[k+j] = -128
			a[2*k+j] = 127
			a[3*k+j] = int8(rng.Uint32())
			a[4*k+j] = int8(1 - 2*(j%2))
			if j%7 == 0 {
				a[5*k+j] = -128
			} else {
				a[5*k+j] = 127
			}
			if j%7 == 0 {
				a[6*k+j] = 127
			} else {
				a[6*k+j] = -128
			}
			a[7*k+j] = int8(rng.IntN(7) - 3)
			if j%53 == 0 {
				a[8*k+j] = -1
			}
			if j%7 != 0 {
				a[9*k+j] = 1
			}
			if j%83 == 0 {
				a[10*k+j] = int8(rng.Uint32()) | 1
			}
			if j%19 == 0 {
				a[11*k+j] = -32
			}
			if j%256 == 255 {
				a[12*k+j] = -127
			}
		}
		checkPalette4(t, a, b, m, k, palDense(a, b, m, k))
	}
	for trial := range 256 {
		m, k := 1+rng.IntN(41), 1+rng.IntN(735)
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for i := range b {
			b[i] = int8(rng.Uint32())
		}
		for i := range a {
			switch trial % 4 {
			case 0:
				a[i] = int8(rng.Uint32())
			case 1:
				a[i] = int8(rng.IntN(3) - 1)
			case 2:
				if rng.IntN(11) == 0 {
					a[i] = int8(rng.Uint32())
				}
			case 3:
				a[i] = int8((rng.IntN(2) * 255) - 128)
			}
		}
		checkPalette4(t, a, b, m, k, palDense(a, b, m, k))
	}
}

func TestPalette4Bounds(t *testing.T) {
	const m, k = 1029, 513
	a, b := make([]int8, m*k), make([]int8, 4*k)
	for i := range b {
		b[i] = int8(i*71 + 25)
	}
	z := checkPalette4(t, a, b, m, k, make([]int32, 4*m))
	if z.Bytes() != 0 || z.WorkLen4() != 0 {
		t.Fatal("empty plan")
	}
	for _, i := range []int{256, 513, 1028} {
		for j := range k {
			if j%7 == 0 {
				a[i*k+j] = -1
			}
		}
	}
	out := make([]int32, 4*m)
	want := palDense(a, b, m, k)
	p := checkPalette4(t, a, b, m, k, want)
	clear(a)
	w := make([]uint32, p.WorkLen4())
	if len(w) != 512 || p.Mul4(out, b, w) != nil || !slices.Equal(out, want) {
		t.Fatal("plan borrowed input")
	}
	if testing.AllocsPerRun(2, func() { _ = p.Mul4(out, b, w); _ = p.MulDirect4(out, b) }) != 0 {
		t.Fatal("product allocation")
	}
	if p.Mul4(out, b[1:], w) != ErrShape || p.Mul4(out[1:], b, w) != ErrShape || p.Mul4(out, b, w[1:]) != ErrShape ||
		p.MulDirect4(out, b[1:]) != ErrShape || p.MulDirect4(out[1:], b) != ErrShape ||
		(*Palette4)(nil).Mul4(nil, nil, nil) != ErrShape || (&Palette4{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("bounds")
	}
	for _, size := range [][2]int{{0, 1}, {1, 0}, {-3, 2}, {1, 131072}, {1, 8}} {
		if p, err := PackPalette4(nil, size[0], size[1]); err != ErrShape || p != nil {
			t.Fatal("invalid size", size)
		}
	}
}
