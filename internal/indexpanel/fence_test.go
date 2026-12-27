//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"os"
	"slices"
	"testing"
)

func checkFence(t *testing.T, x []shiftMask, k int) {
	t.Helper()
	want := checkPriceAll(x, 2)
	p, report := fencePlan(x, k, 10000000)
	if p == nil || p.Bytes() != want.size || p.Stats().Adds != want.adds ||
		report.Bytes != want.size || report.Adds != want.adds || report.Path != "links" {
		t.Fatal(x, k, report, want)
	}
	testStepProduct(t, x, p)
	if z, info := fencePlan(x, k, 0); z != nil || info.Tests != 1 {
		t.Fatal(info)
	}
}

func TestFenceAll(t *testing.T) {
	upper := 6
	if os.Getenv("FMATRIX_STEPS") == "full" {
		upper = 8
	}
	n := 0
	for m := 1; m <= upper; m++ {
		x := make([]shiftMask, m)
		for code := 0; code < 1<<(2*m); code++ {
			for j := range x {
				x[j][0] = uint64(code>>(2*j)) & 3
			}
			checkFence(t, x, 2)
			n++
		}
	}
	t.Log("arbitrary two-bit matrices", n)
	r := rand.New(rand.NewPCG(359, 367))
	trials := 90
	if upper == 8 {
		trials = 900
	}
	for i := 0; i < trials; i++ {
		x := make([]shiftMask, 5+r.IntN(55))
		for j := range x {
			v := shiftMask{r.Uint64(), r.Uint64()}
			switch i % 7 {
			case 0:
				v = shiftMask{v[0] & 3, v[1] & 3}
			case 1:
				if j > 0 && j%2 != 0 {
					v = x[j-1]
				}
			case 2:
				if j > 1 {
					v = x[j%2]
				}
			case 3:
				if j > 2 {
					v = x[j%3]
					if j/3%2 != 0 {
						v = shiftMask{^v[0], ^v[1]}
					}
				}
			case 4:
				if j >= len(x)/2 {
					v = x[len(x)-1-j]
				}
			case 5:
				v = shiftMask{uint64(j) & 7, 1 << 63}
			}
			x[j] = v
		}
		checkFence(t, x, 128)
	}
}

func TestFenceLimits(t *testing.T) {
	if _, _, err := PackFence([]int8{0}, 1, 1, -2); err != ErrShape {
		t.Fatal(err)
	}
	if _, _, err := PackFence([]int8{-1}, 1, 1, 8); err != ErrShape {
		t.Fatal(err)
	}
	x := make([]shiftMask, 271)
	for i := range x {
		x[i][1] = 1 << 63
		x[i][0] = uint64(i % 3)
	}
	a := priceMatrix(x, 128)
	for _, cap := range []int{-1, 0, 8} {
		p, s, e := PackFence(a, len(x), 128, cap)
		q, v, err := PackPriced(a, len(x), 128, 2, cap)
		if e != nil || err != nil || s.Path != "suffix" || s.Tests != 24*len(x)+1 || v != s.ParentSearch ||
			!slices.Equal(p.code, q.code) {
			t.Fatal(v, s, e, err)
		}
		testStepProduct(t, x, p)
	}
}

func TestFenceAlternation(t *testing.T) {
	for _, m := range []int{2, 3, 9, 45, 256, 257, 65535} {
		if m > 257 && os.Getenv("FMATRIX_STEPS") != "full" {
			continue
		}
		for _, b := range []uint64{255, 0, 85} {
			x := make([]shiftMask, m)
			for i := range x {
				x[i][0] = 255
				if i&1 != 0 {
					x[i][0] = b
				}
			}
			p, s := fencePlan(x, 8, 24*m)
			if p == nil || s.Path != "links" || s.Tests > 24*m || s.Extensions != 0 {
				t.Fatal(m, b, s)
			}
			if m <= 45 {
				want := checkPriceAll(x, 2)
				if want.size != p.Bytes() || want.adds != p.Stats().Adds {
					t.Fatal(m, b, want, s)
				}
			}
			testStepProduct(t, x, p)
			if m >= 256 {
				t.Log("alternating", m, b, s.Tests, s.Parents)
			}
		}
	}
}

// This arrangement collapses an XOR of the low and rotated
// high halfwords to one bucket for every distinct row.
func TestFenceOffset(t *testing.T) {
	for _, n := range []int{19, 257, 32767} {
		if n > 257 && os.Getenv("FMATRIX_STEPS") != "full" {
			continue
		}
		x := make([]shiftMask, 2*n)
		for j := range n {
			u := uint64(j / 2)
			if j%2 != 0 {
				u = 65535 - u
			}
			w := 3 | u<<7 | u<<32
			x[2*j], x[2*j+1] = shiftMask{w}, shiftMask{w}
		}
		p, s, e := PackFence(priceMatrix(x, 48), len(x), 48, 8)
		if e != nil || s.Path != "links" || s.Tests > 24*len(x) {
			t.Fatal(n, s, e)
		}
		if n == 19 {
			want := checkPriceAll(x, 2)
			if s.Bytes != want.size || s.Adds != want.adds {
				t.Fatal(s, want)
			}
		}
		t.Log("offset", n, s.Tests, s.Parents, s.Hits)
		testStepProduct(t, x, p)
	}
}

func TestFenceDoublets(t *testing.T) {
	for _, copies := range []int{1, 2} {
		for _, n := range []int{4, 257, 32767} {
			if n > 257 && os.Getenv("FMATRIX_STEPS") != "full" {
				continue
			}
			x := make([]shiftMask, 2*n)
			k := 32
			if copies == 2 {
				k = 64
			}
			for j := 0; j < n; j++ {
				u := uint64(j / 2)
				if j%2 != 0 {
					u = 65535 - u
				}
				w := 0xffff0000 | u
				if copies == 2 {
					w = 0xffffffff00000000 | u<<16 | u
				}
				x[2*j], x[2*j+1] = shiftMask{w}, shiftMask{w}
			}
			plan, s, e := PackFence(priceMatrix(x, k), len(x), k, 8)
			want := shiftPrice{56 + 7*(n-2), 50 + 3*(n-2)}
			if copies == 2 {
				want = shiftPrice{104 + 8*(n-2), 98 + 4*(n-2)}
			}
			if e != nil || s.Path != "links" || s.Hits != n-2 || s.Bytes != want.size || s.Adds != want.adds {
				t.Fatal(copies, n, s, want, e)
			}
			t.Log("copies, pairs, tests, candidates, hits", copies, n, s.Tests, s.Parents, s.Hits)
			testStepProduct(t, x, plan)
		}
	}
}
