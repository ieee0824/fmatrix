//go:build chainbench || armprobe

package blockdot

import (
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

func TestModalPair(t *testing.T) {
	check := func(c, e int) {
		h := modalPair(c, e)
		x, y := modalCounts(h)
		if h>>31 != 1 || x != c || y != e {
			t.Fatalf("(%d,%d) -> %08x -> (%d,%d)", c, e, h, x, y)
		}
	}
	// Every possible arc length, both endpoints at each boundary,
	// and both orientations including the half-turn tie.
	for c := 1; c < 65536; c++ {
		check(c, 1)
		check(c, 65536-c)
		check(c, (65537-c)/2)
	}
	for e := 1; e < 65536; e++ {
		for _, c := range []int{1, 127, 128, 255, 256, 257, 32767, 32768, 32769, 65535} {
			if c+e <= 65536 {
				check(c, e)
			}
		}
	}
	rng := rand.New(rand.NewPCG(94945, 7533))
	for range 1 << 18 {
		a := rng.IntN(65535) + 1
		check(a, 1+rng.IntN(65536-a))
	}
}

func TestModalHeader(t *testing.T) {
	for _, v := range []int8{-128, -1, 1, 127} {
		for n := 1; n <= 65536; n++ {
			for _, z := range [][2]int{{n, 0}, {0, n}, {n, 65536 - n}, {min(n, 1), n - 1}, {min(n, 127), max(n-127, 0)}} {
				c, e := z[0], z[1]
				h := modalTag(v, c, e)
				a, x, y := modalDecode(h)
				extra := a == 0 && x > 0
				if extra {
					a = v
				}
				if x != c || y != e || c != 0 && a != v || c == 0 && a != 0 || extra != (c > 128 && e > 0) {
					t.Fatalf("v=%d c=%d e=%d %08x decoded as %d %d %d", v, c, e, h, a, x, y)
				}
			}
		}
	}
}

func TestModalThreshold(t *testing.T) {
	const k int64 = 65536
	needed := func(limit int64) int64 {
		return k + 1 + 255*k + 255*(limit*k-limit*(limit+1)/2) + (k-limit-1)*(k-limit)/2
	}
	if needed(128) > 1<<32 || needed(129) <= 1<<32 {
		t.Fatal("header bound")
	}
	// Try every value and every allowed number of explicit entries
	// for the reclaimed frequency, including both sign boundaries.
	for b := 1; b <= 255; b++ {
		for e := 1; e <= 65536-128; e++ {
			h := modalTag(int8(b), 128, e)
			v, c, r := modalDecode(h)
			if v != int8(b) || c != 128 || r != e {
				t.Fatalf("128: v=%d e=%d h=%08x", b, e, h)
			}
		}
	}
}

func TestModalAllPairs(t *testing.T) {
	if os.Getenv("FMATRIX_MODAL_EXHAUSTIVE") != "1" {
		t.Skip("set FMATRIX_MODAL_EXHAUSTIVE=1 for all positive count pairs")
	}
	var n uint64
	for c := 1; c < 65536; c++ {
		for e := 1; e <= 65536-c; e++ {
			h := modalTag(-128, c, e)
			v, x, y := modalDecode(h)
			if x != c || y != e || c <= 128 && v != -128 || c > 128 && v != 0 {
				t.Fatal(c, e, h, v, x, y)
			}
			n++
		}
	}
	if n != 65536*65535/2 {
		t.Fatal(n)
	}
	t.Logf("checked %d count pairs", n)
}

// Try every possible choice of value and every number of omitted
// coefficients. The test does not use the mode to obtain its target.
func modalBest(row []int8) int {
	var hist [256]int
	z := 0
	for _, v := range row {
		if v != 0 {
			hist[uint8(v)]++
			z++
		}
	}
	best := 4 + 3*z
	for _, n := range hist {
		for c := 1; c <= n; c++ {
			size := 4 + 3*z - c
			if c > 128 && c < z {
				size++
			}
			best = min(best, size)
		}
	}
	return best
}

func TestModalMinimum(t *testing.T) {
	values := []int8{0, 127, -128, 1, -1}
	limit := 1
	for k := 1; k <= 7; k++ {
		limit *= len(values)
		a := make([]int8, k)
		for code := range limit {
			x := code
			for i := range a {
				a[i] = values[x%len(values)]
				x /= len(values)
			}
			p, err := PackModal4(a, 1, k, ModalBytes)
			if err != nil || p.Bytes() != modalBest(a) {
				t.Fatal(k, a, err, p)
			}
		}
	}
}

func modalWant(a, b []int8, m, k int) []int32 {
	y := make([]int32, 4*m)
	for i := range m {
		var acc [4]int64
		for j, v := range a[i*k : (i+1)*k] {
			for d := range 4 {
				acc[d] += int64(v) * int64(b[4*j+d])
			}
		}
		for d, x := range acc {
			if x != int64(int32(x)) {
				panic("invalid oracle")
			}
			y[i*4+d] = int32(x)
		}
	}
	return y
}

func testModalMatrix(t *testing.T, a []int8, m, k int, seed uint64) {
	t.Helper()
	rng := rand.New(rand.NewPCG(seed, 999))
	b := make([]int8, 4*k)
	bs := make([]int8, len(b))
	for i := range b {
		b[i] = int8(rng.Uint32())
		bs[i] = []int8{-128, 127, -1, 1}[i%4]
	}
	one, two := modalWant(a, b, m, k), modalWant(a, bs, m, k)
	minBytes := 0
	for i := range m {
		for j := 0; j < k; j += 65536 {
			minBytes += modalBest(a[i*k+j : i*k+min(k, j+65536)])
		}
	}
	for _, rule := range []ModalRule{ModalBytes, ModalFour, ModalDirect} {
		src := slices.Clone(a)
		p, err := PackModal4(src, m, k, rule)
		if err != nil {
			t.Fatal(err)
		}
		clear(src)
		full := 3*scalarNonzero(a) + 4*m*((k+65535)/65536)
		if p.Bytes() < minBytes || p.Bytes() > full || (rule == ModalBytes && p.Bytes() != minBytes) ||
			(rule == ModalDirect && p.Bytes() != full) || p.WorkLen4() != 0 {
			t.Fatal("storage", rule, m, k, p.Bytes(), minBytes, full)
		}
		for r, x := range [][]int8{b, bs} {
			want := one
			if r == 1 {
				want = two
			}
			dst := make([]int32, 4*m+2)
			dst[0], dst[4*m+1] = 38498, -113222
			for _, fn := range []func([]int32, []int8, []uint32) error{p.MulGo4, p.Mul4} {
				for i, u := range want {
					dst[i+1] = ^u
				}
				if err := fn(dst[1:4*m+1:4*m+1], x, nil); err != nil ||
					!slices.Equal(want, dst[1:4*m+1]) || dst[0] != 38498 || dst[4*m+1] != -113222 {
					t.Fatal("product", m, k, rule, r, err, dst, want)
				}
			}
		}
	}
}

func TestModalProducts(t *testing.T) {
	const m = 6
	for _, k := range []int{1, 2, 3, 4, 7, 8, 9, 127, 128, 129, 255, 256, 257, 258, 512, 1025, 32769, 65535, 65536, 65537, 131071} {
		a := make([]int8, m*k)
		for j := range k {
			a[j] = -128
			a[k+j] = 127
			if j != k-1 {
				a[2*k+j] = 1
			} else {
				a[2*k+j] = -1
			}
			if j%7 == 0 {
				a[3*k+j] = int8((j % 255) + 1)
			}
			a[4*k+j] = int8(j + 7)
		}
		testModalMatrix(t, a, m, k, uint64(k))
	}
	r := rand.New(rand.NewPCG(54138, 3334))
	for trial := range 128 {
		k := r.IntN(2072) + 1
		a := make([]int8, m*k)
		for j := range a {
			switch trial % 3 {
			case 0:
				if r.IntN(2) == 0 {
					a[j] = []int8{-1, -128, 1, 2, 3}[r.IntN(5)]
				}
			case 1:
				if r.IntN(5) == 0 {
					a[j] = int8(j/k + 1)
				}
			default:
				a[j] = int8(r.Uint32())
			}
		}
		testModalMatrix(t, a, m, k, uint64(trial))
	}
}

func TestModalShape(t *testing.T) {
	for _, a := range [][2]int{{0, 1}, {1, 0}, {-1, 1}, {1, -1}, {1, 2}, {1, 131072}, {1 << 30, 65536}} {
		if _, err := PackModal4([]int8{4}, a[0], a[1], ModalBytes); err != ErrShape {
			t.Fatal(a, err)
		}
	}
	for _, r := range []ModalRule{-1, ModalDirect + 1} {
		if _, err := PackModal4([]int8{4}, 1, 1, r); err != ErrShape {
			t.Fatal(r, err)
		}
	}
	var p *Modal4
	if p.MulGo4(nil, nil, nil) != ErrShape || p.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for _, a := range [][]int8{{0, 0, 0}, {-128, 1, -128}} {
		p, err := PackModal4(a, 1, 3, ModalBytes)
		if err != nil {
			t.Fatal(err)
		}
		var dst [4]int32
		var b [12]int8
		if p.Mul4(dst[:3], b[:], nil) != ErrShape || p.Mul4(dst[:], b[:11], nil) != ErrShape {
			t.Fatal("shape")
		}
		if testing.AllocsPerRun(16, func() {
			if p.Mul4(dst[:], b[:], nil) != nil {
				panic("mul")
			}
		}) != 0 {
			t.Fatal("allocation")
		}
	}
}
