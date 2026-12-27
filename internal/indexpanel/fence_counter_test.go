//go:build !armprobe

package indexpanel

import (
	"os"
	"testing"
)

// The high part is the complement of a monotone comparison in the
// low part. Rotating the increasing bits onto the decreasing ones
// deliberately collapses the first stage of the old index.
func fenceUnique() []shiftMask {
	x := make([]shiftMask, 25)
	for i := range x {
		u := uint64(i/3 + 1)
		switch i % 3 {
		case 1:
			u = 15 | u<<4
		case 2:
			u = 255 | u<<8
		}
		x[i][0] = u | (4095^u)<<17
	}
	return x
}

func fenceBridges(r, n int, odd bool) []shiftMask {
	var x []shiftMask
	if odd {
		x = append(x, shiftMask{1 << (r + 17)})
	}
	u := uint64(1)<<r - 1
	h := shiftMask{u << 17}
	x = append(x, h)
	for i := range n {
		v := uint64(i/2 + 1)
		if i%2 != 0 {
			v = u - uint64(i/2)
		}
		p := shiftMask{(u^v)<<17 | v | 3<<r}
		x = append(x, p, p, h)
	}
	return x
}

func TestFenceCollision(t *testing.T) {
	x := fenceUnique()
	want := shiftPrice{325, 300}
	if c := checkPriceAll(x, 2); c != want {
		t.Fatal(c)
	}
	p, s, err := PackFence(priceMatrix(x, 29), len(x), 29, -1)
	if err != nil || s.Path != "suffix" || s.Tests != 601 || s.Bytes != 325 || s.Adds != 300 || p.Stats().Literals != 25 {
		t.Fatal(err, s)
	}
	testStepProduct(t, x, p)
	t.Log("no legal parent", s.Path, s.Tests, s.Inspected)
}

func TestFenceBridge(t *testing.T) {
	for _, arg := range [][2]int{{5, 5}, {8, 72}, {15, 21844}} {
		r, n := arg[0], arg[1]
		if n > 72 && os.Getenv("FMATRIX_STEPS") != "full" {
			continue
		}
		for _, odd := range []bool{false, true} {
			x := fenceBridges(r, n, odd)
			k := r + 17
			want := shiftPrice{r + 1 + n*(r+9), r + n*(r+4)}
			if odd {
				want.size += 2
				want.adds++
				k++
			}
			if n <= 5 && checkPriceAll(x, 2) != want {
				t.Fatal("small oracle", odd, want)
			}
			cap := -1
			if n > 72 {
				cap = 8
			}
			p, s, e := PackFence(priceMatrix(x, k), len(x), k, cap)
			if e != nil || s.Bytes != want.size || s.Adds != want.adds {
				t.Fatal(r, n, odd, s, e, want)
			}
			if n >= 72 && (s.Path != "suffix" || s.Tests != 24*len(x)+1) {
				t.Fatal(s)
			}
			if n == 72 && s.Inspected < uint64(n-1)*uint64(2*n-1) {
				t.Fatal(s)
			}
			t.Log("bridge", r, n, odd, s.Path, s.Tests, s.Inspected, s.Bytes, s.Adds)
			testStepProduct(t, x, p)
		}
	}
}
