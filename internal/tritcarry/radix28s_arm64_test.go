//go:build arm64 && !purego

package tritcarry

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// Produce a dense reference independently of the production packer.
func fixture28S(z []int8, m, k int) []int8 {
	a := make([]int8, m*k)
	for row := 0; row < m; row += 10 {
		for lane := range 2 {
			for j := range k {
				// The first two lanes visit all 243 codes, including -1,-2.
				code := (j + k*lane + 13*row) % 243
				if k == MaxInner {
					// Equal-sign answers, then the signed maxima of P (and T),
					// A, C and B. Several intermediate products wrap int32.
					codes := [...]int{0, 242, 6, 236, 168, 74, 132, 110, 116, 126}
					code = codes[(row/5+lane)%len(codes)]
				}
				var p int
				for h, weight := range [...]int{1, -3, 9, 28, 84} {
					a[(row+2*h+lane)*k+j] = int8(code%3 - 1)
					p += weight * (code%3 - 1)
					code /= 3
				}
				z[row/5*k+16*(j/8)+8*lane+j%8] = int8(p)
			}
		}
	}
	return a
}

func check28S(t *testing.T, dst []int32, z, b []int8, m, k, n int) {
	t.Helper()
	if n == 1 && !cpu.ARM64.HasASIMDDP || n == 2 && !cpu.ARM64.HasI8MM {
		t.Skip("required SIMD unavailable")
	}
	a := fixture28S(z, m, k)
	for j := range b {
		b[j] = int8(17*j - 128 + 29*(j/n) + j*j + j/5)
		if k == MaxInner {
			b[j] = [2]int8{-128, 127}[j%n]
		}
	}
	if k != MaxInner {
		b[len(b)-1] = 127
	}
	want := make([]int32, len(dst))
	for i := range want {
		for j := range k {
			want[i] += int32(a[i/n*k+j]) * int32(b[j*n+i%n])
		}
	}
	prevZ, prevB, lookup := slices.Clone(z), slices.Clone(b), table28
	for _, rows := range []int{10, 30} {
		for _, table := range []bool{true, false} {
			for i := range dst {
				dst[i] = 123456789
			}
			if !stream28S(dst, z, b, m, k, n, rows, table) {
				t.Fatal("native reader skipped")
			}
			for i, v := range dst {
				if want[i] != v {
					t.Fatalf("m=%d k=%d n=%d rows=%d table=%t index=%d got=%d want=%d",
						m, k, n, rows, table, i, v, want[i])
				}
			}
			if !slices.Equal(z, prevZ) || !slices.Equal(b, prevB) || lookup != table28 {
				t.Fatal("input or lookup modified")
			}
		}
	}
}

func TestStream28SNative(t *testing.T) {
	for _, mk := range [][2]int{{10, 128}, {20, 256}, {30, 128}, {40, 256}, {50, 384}, {60, 1024},
		{70, 128}, {80, 256}, {120, 128}, {230, 128}, {240, 256}, {50, MaxInner}} {
		m, k := mk[0], mk[1]
		for _, n := range []int{1, 2} {
			z, b := make([]int8, m/5*k+1)[1:], make([]int8, k*n+3)[3:]
			d := make([]int32, m*n+2)
			d[0], d[len(d)-1] = 91817, -912121
			check28S(t, d[1:len(d)-1], z, b, m, k, n)
			if d[0] != 91817 || d[len(d)-1] != -912121 {
				t.Fatal("output guard")
			}
		}
	}
}

func TestStream28SRightBasis(t *testing.T) {
	const m, k = 80, 128
	z := make([]int8, m*k/5)
	a := fixture28S(z, m, k)
	for _, n := range []int{1, 2} {
		b, d := make([]int8, k*n), make([]int32, m*n)
		for p := range b {
			b[p] = [2]int8{-128, 127}[(p/n+p%n)%2]
			for _, table := range []bool{true, false} {
				if !stream28S(d, z, b, m, k, n, 30, table) {
					t.Skip("native reader unavailable")
				}
				for i, v := range d {
					var want int32
					if i%n == p%n {
						want = int32(a[(i/n)*k+p/n]) * int32(b[p])
					}
					if v != want {
						t.Fatalf("n=%d b=%d dst=%d table=%t got %d want %d", n, p, i, table, v, want)
					}
				}
			}
			b[p] = 0
		}
	}
}

func TestStream28SReject(t *testing.T) {
	for _, table := range []bool{true, false} {
		if stream28S(nil, nil, nil, 10, 128, 4, 30, table) || stream28S(nil, nil, nil, 10, 128, 1, 40, table) {
			t.Fatal("unsupported dimensions accepted")
		}
	}
}
