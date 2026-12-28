//go:build !purego

package tritcarry

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// Every octet of the right operand is checked independently. Both lanes
// include all 243 source words as well as p=-1 and -2 (TBL index 64).
func checkWide28Identity(t *testing.T, dst []int32, z, w []int8, m, n int) {
	t.Helper()
	const k = 256
	if !cpu.ARM64.HasI8MM {
		t.Skip("I8MM unavailable")
	}
	a := make([]int8, m*k)
	for block := 0; block < m/10; block++ {
		for lane := range 2 {
			for h := range k {
				code := (h + 41*block + 101*lane) % 243
				p := 0
				for j, c := range [5]int{1, -3, 9, 28, 84} {
					x := code%3 - 1
					code /= 3
					a[(10*block+2*j+lane)*k+h] = int8(x)
					p += c * x
				}
				z[block*2*k+16*(h/8)+lane*8+h%8] = int8(p)
			}
		}
	}
	original := slices.Clone(z)
	// A single nonzero per right column makes cancellation across
	// depths impossible, including the last column of a short batch.
	for t0 := 0; t0 < k; t0 += n {
		clear(w)
		want := make([]int32, n*m)
		for col := range n {
			h := t0 + col
			if h >= k {
				break
			}
			v := [4]int8{-128, 127, -1, 1}[h%4]
			w[(h&^7)*n+8*col+h%8] = v
			for row := range m {
				want[row*n+col] = int32(v) * int32(a[row*k+h])
			}
		}
		expectedRight := slices.Clone(w)
		for _, lookup := range []bool{false, true} {
			for i := range dst {
				dst[i] = -1000000
			}
			if !wide28(dst, z, w, m, k, n, lookup) {
				t.Fatal("unexpected fallback", n, lookup)
			}
			if !slices.Equal(dst, want) {
				for i, v := range want {
					if dst[i] != v {
						t.Fatalf("lookup=%v n=%d depth=%d row=%d got %d want %d", lookup, n, t0+i%n, i/n, dst[i], v)
					}
				}
			}
			if !slices.Equal(z, original) || !slices.Equal(w, expectedRight) {
				t.Fatal("input modified", n, lookup)
			}
		}
	}
}

func TestRadix28WideIdentity(t *testing.T) {
	const m, k = 20, 256
	for _, n := range []int{4, 6, 8} {
		d := make([]int32, m*n+2)
		d[0], d[len(d)-1] = 19870, -17321
		checkWide28Identity(t, d[1:len(d)-1], make([]int8, m*k/5+3)[3:],
			make([]int8, n*k+5)[5:], m, n)
		if d[0] != 19870 || d[len(d)-1] != -17321 {
			t.Fatal("output guard", n)
		}
	}
}
