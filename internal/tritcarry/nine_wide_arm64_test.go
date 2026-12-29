//go:build !purego

package tritcarry

import (
	"math"
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// Each selected depth is the only nonzero in its right column. Generate
// both operands here without using either the Go packer or its inverse.
func checkNineWideOneHot(t *testing.T, dst []int32, z, w []int8, m, k int) {
	t.Helper()
	if !cpu.ARM64.HasI8MM {
		t.Skip("I8MM unavailable")
	}
	a := make([]int8, m*k)
	for g := range m / 18 {
		for lane := range 2 {
			for h := range k {
				code := (g*k + h + lane*11833) % 19683
				p, q := 0, 0
				for j, weight := range [9][2]int{{1, 0}, {-3, 0}, {-9, 0}, {-64, 0}, {0, 2}, {0, -10}, {0, -28}, {0, -86}, {18, 1}} {
					digit := code%3 - 1
					code /= 3
					p += digit * weight[0]
					q += digit * weight[1]
					a[(g*18+2*j+lane)*k+h] = int8(digit)
				}
				pos := 4*k*g + 32*(h/8) + 8*lane + h%8
				z[pos], z[pos+16] = int8(p), int8(q)
			}
		}
	}
	original := slices.Clone(z)
	for base := 0; base < k; base += 4 {
		clear(w)
		factors := [4]int8{-128, 127, -1, 1}
		for col, v := range factors {
			h := base + col
			w[32*(h/8)+8*col+h%8] = v
		}
		right := slices.Clone(w)
		for i := range dst {
			dst[i] = math.MinInt32
		}
		if !wideNine(dst, z, w, m, k) {
			t.Fatal("unexpected fallback")
		}
		for i, got := range dst {
			row, col := i/4, i%4
			want := int32(a[row*k+base+col]) * int32(factors[col])
			if got != want {
				t.Fatalf("row=%d depth=%d col=%d got=%d want=%d", row, base+col, col, got, want)
			}
		}
		if !slices.Equal(original, z) || !slices.Equal(right, w) {
			t.Fatal("input modified")
		}
	}
}

func TestNineWideAlphabet(t *testing.T) {
	const k = 128
	const m = 18 * ((19683 + k - 1) / k)
	dst := make([]int32, 4*m+2)
	dst[0], dst[len(dst)-1] = -1818, 9191
	checkNineWideOneHot(t, dst[1:len(dst)-1], make([]int8, m/18*4*k+1)[1:], make([]int8, k*4+7)[7:], m, k)
	if dst[0] != -1818 || dst[len(dst)-1] != 9191 {
		t.Fatal("output guard")
	}
}

func TestNineWideOverflow(t *testing.T) {
	if !cpu.ARM64.HasI8MM {
		t.Skip("I8MM unavailable")
	}
	const m, k = 36, MaxInner
	// For equal e,t the intermediate 256*e+128*t overflows before
	// subtracting 128*t. The subsequent exact shift must still work.
	a := make([]int8, m*k)
	for row := range m {
		x := int8(1 - 2*(row%2))
		if row >= 18 {
			x = -x
		}
		if row/2%9 == 1 || row/2%9 == 3 {
			x = -x
		}
		for h := range k {
			a[row*k+h] = x
		}
	}
	p, err := PackNine(a, m, k)
	if err != nil {
		t.Fatal(err)
	}
	factors := [4]int8{-128, 127, -1, 1}
	right := make([]int8, 4*k)
	for i := range right {
		right[i] = factors[(i/8)%4]
	}
	dst := make([]int32, 4*m)
	if !wideNine(dst, p.data, right, m, k) {
		t.Fatal("unexpected fallback")
	}
	for j, got := range dst {
		want := int32(a[(j/4)*k]) * int32(factors[j%4]) * k
		if got != want {
			t.Fatalf("row=%d col=%d got=%d want=%d", j/4, j%4, got, want)
		}
	}
}

func TestNineWideInvalid(t *testing.T) {
	const m, k = 18, 128
	out := make([]int32, 4*m)
	z, w := make([]int8, 4*k), make([]int8, 4*k)
	for _, shape := range [][2]int{{0, k}, {m - 1, k}, {m + 1, k}, {m, 0}, {m, k + 1}, {m, 65536}, {math.MaxInt - 7, k}} {
		if wideNine(out, z, w, shape[0], shape[1]) {
			t.Fatal(shape)
		}
	}
	if wideNine(out[1:], z, w, m, k) || wideNine(out, z[1:], w, m, k) || wideNine(out, z, w[1:], m, k) {
		t.Fatal("short slice")
	}
}
