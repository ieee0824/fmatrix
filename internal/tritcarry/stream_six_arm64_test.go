//go:build arm64 && !purego

package tritcarry

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func checkStreamSix(t *testing.T, dst []int32, z, b []int8, m, k, n int) {
	t.Helper()
	if n == 1 && !cpu.ARM64.HasASIMDDP || n == 2 && !cpu.ARM64.HasI8MM {
		t.Skip("required SIMD unavailable")
	}
	for j := range b {
		b[j] = int8(13*j + 47*(j/n) + j*j + (j / 9) - 128)
		if k == MaxInner {
			b[j] = [2]int8{-128, 127}[j%n]
		}
	}
	b[0] = -128
	if k != MaxInner {
		b[len(b)-1] = 127
	}
	want := make([]int32, len(dst))
	for row := 0; row < m; row += 10 {
		for j := range k {
			for r := range 2 {
				code := (j*131 + 23*r + row*7) % 243
				if k == MaxInner {
					code = ((row/10 + r) % 2) * 242
				}
				// Independent nearest integer, using odd symmetry.
				x := code - 121
				v := (256*max(x, -x) + 121) / 243
				if x > 0 {
					v = -v
				}
				z[row/10*2*k+16*(j/8)+8*r+j%8] = int8(v)
				for d := 4; d >= 0; d-- {
					for c := range n {
						want[(row+2*d+r)*n+c] += int32(code%3-1) * int32(b[j*n+c])
					}
					code /= 3
				}
			}
		}
	}
	ref := make([]int32, len(dst))
	mulGo(ref, z, b, m, k, n)
	if !slices.Equal(ref, want) {
		t.Fatal("portable oracle mismatch")
	}
	prevZ, prevB := slices.Clone(z), slices.Clone(b)
	for _, rows := range []int{10, 30} {
		for j := range dst {
			dst[j] = 123456789
		}
		if !streamSix(dst, z, b, m, k, n, rows) {
			t.Fatal("native reader skipped")
		}
		for i, v := range dst {
			if want[i] != v {
				t.Fatalf("m=%d k=%d n=%d rows=%d index=%d got=%d want=%d", m, k, n, rows, i, v, want[i])
			}
		}
		if !slices.Equal(z, prevZ) || !slices.Equal(b, prevB) {
			t.Fatal("input changed")
		}
	}
}

func TestStreamSixNative(t *testing.T) {
	for _, mk := range [][2]int{{10, 128}, {20, 256}, {30, 128}, {40, 256}, {50, 384}, {60, 1024}, {70, 256}, {80, 128}, {120, 128}, {230, 128}, {240, 256}, {50, MaxInner}} {
		m, k := mk[0], mk[1]
		for _, n := range []int{1, 2} {
			z, b := make([]int8, m/5*k+1)[1:], make([]int8, k*n+3)[3:]
			d := make([]int32, m*n+2)
			d[0], d[len(d)-1] = 91817, -912121
			checkStreamSix(t, d[1:len(d)-1], z, b, m, k, n)
			if d[0] != 91817 || d[len(d)-1] != -912121 {
				t.Fatal("output guard")
			}
		}
	}
}

func TestStreamSixRightBasis(t *testing.T) {
	const m, k = 80, 128
	a, z := make([]int8, m*k), make([]int8, m*k/5)
	for i := range a {
		a[i] = int8((11*i+i/13+31*(i/k))%29%3) - 1
	}
	if !packGo(z, a, m, k) {
		t.Fatal("pack")
	}
	for _, n := range []int{1, 2} {
		b, d := make([]int8, k*n), make([]int32, m*n)
		for p := range b {
			b[p] = [2]int8{-128, 127}[(p/n+p%n)%2]
			if !streamSix(d, z, b, m, k, n, 30) {
				t.Skip("native reader unavailable")
			}
			for i, v := range d {
				var want int32
				if i%n == p%n {
					want = int32(a[(i/n)*k+p/n]) * int32(b[p])
				}
				if v != want {
					t.Fatalf("n=%d b=%d dst=%d got %d want %d", n, p, i, v, want)
				}
			}
			b[p] = 0
		}
	}
}

func TestStreamSixReject(t *testing.T) {
	if streamSix(nil, nil, nil, 10, 128, 4, 30) || streamSix(nil, nil, nil, 10, 128, 1, 40) {
		t.Fatal("unsupported columns or rows")
	}
}
