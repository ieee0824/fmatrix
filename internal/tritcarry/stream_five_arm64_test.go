//go:build arm64 && !purego

package tritcarry

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func stream87Supported(n int) bool {
	return (n == 1 && cpu.ARM64.HasASIMDDP) || (n == 2 && cpu.ARM64.HasI8MM)
}

// Construct all trit words with an independent signed-code encoder
// and dot the original digits, without projecting the encoded values.
func stream87Fixture(m, k, n int) ([]int8, []int8, []int32) {
	z, b := make([]int8, m/5*k+2), make([]int8, n*k+4)
	z[0], z[len(z)-1], b[2], b[len(b)-1] = -73, 77, -63, 67
	y := make([]int32, m*n)
	for t := range k {
		for j := range n {
			value := int8((87*t+53*t*j+13*j+t/7)%256 - 128)
			if k == MaxInner {
				value = [...]int8{-128, 127}[j]
			}
			b[3+t*n+j] = value
		}
	}
	for i := 0; i < m; i += 10 {
		for t := range k {
			for r := range 2 {
				x := (i*19 + 2*t + r) % 243
				if k == MaxInner {
					x = 242 * r
				}
				var q int
				for j, weight := range [5]int{1, 3, 9, 27, 87} {
					v := x%3 - 1
					x /= 3
					q += weight * v
					for h := range n {
						y[(i+2*j+r)*n+h] += int32(v) * int32(b[3+t*n+h])
					}
				}
				z[1+i/10*2*k+(t/8)*16+8*r+t%8] = int8(q)
			}
		}
	}
	return z, b, y
}

func TestStream87Native(t *testing.T) {
	for _, n := range []int{1, 2} {
		if !stream87Supported(n) {
			continue
		}
		for _, s := range [][2]int{{10, 128}, {20, 128}, {30, 256}, {40, 128}, {50, 384},
			{60, 1024}, {70, 256}, {80, 128}, {100, 512}, {230, 128}, {240, 256}, {40, MaxInner}} {
			m, k := s[0], s[1]
			z, b, want := stream87Fixture(m, k, n)
			origZ, origB := slices.Clone(z), slices.Clone(b)
			dst := make([]int32, len(want)+2)
			dst[0], dst[len(dst)-1] = 1<<30, -1<<30
			for _, rows := range []int{10, 40} {
				out := dst[1 : len(dst)-1]
				for j := range out {
					out[j] = 12345678
				}
				if !streamFive(out, z[1:len(z)-1], b[3:len(b)-1], m, k, n, rows, Half87) {
					t.Fatal("skipped", s, n, rows)
				}
				for j, v := range want {
					if out[j] != v {
						t.Fatalf("m=%d k=%d n=%d rows=%d index=%d got=%d want=%d", m, k, n, rows, j, out[j], v)
					}
				}
				if dst[0] != 1<<30 || dst[len(dst)-1] != -1<<30 || !slices.Equal(origZ, z) || !slices.Equal(origB, b) {
					t.Fatal("bounds", s, n, rows)
				}
			}
		}
	}
}

func TestStream87Positions(t *testing.T) {
	const m, k = 70, 128
	a, z := make([]int8, m*k), make([]int8, m/5*k)
	for i := range a {
		a[i] = int8((i*17+i/7+i/k*11)%37%3) - 1
	}
	if !packFiveGo(z, a, m, k) {
		t.Fatal("fixture")
	}
	for _, n := range []int{1, 2} {
		if !stream87Supported(n) {
			continue
		}
		b, out := make([]int8, k*n), make([]int32, m*n)
		for j := range b {
			b[j] = int8(-128 + 255*((j/n+j%n)%2))
			if !streamFive(out, z, b, m, k, n, 40, Half87) {
				t.Fatal("skipped native")
			}
			for i, got := range out {
				var want int32
				if i%n == j%n {
					want = int32(a[i/n*k+j/n]) * int32(b[j])
				}
				if got != want {
					t.Fatal(n, i, j, got, want)
				}
			}
			b[j] = 0
		}
	}
}

func TestStream87RejectsOtherModes(t *testing.T) {
	for _, c := range []WideCode{Six, Half84} {
		if streamFive(nil, nil, nil, 10, 128, 1, 40, c) {
			t.Fatal("unsupported code")
		}
	}
	if streamFive(nil, nil, nil, 10, 128, 3, 40, Half87) || streamFive(nil, nil, nil, 10, 128, 1, 30, Half87) {
		t.Fatal("unsupported shape")
	}
}
