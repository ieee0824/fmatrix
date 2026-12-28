//go:build arm64 && !purego

package tritcarry

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// Construct the quotient from the signed integer directly, without
// calling encode or packGo. The two endpoints force 3*U to wrap at
// MaxInner, even though each final scaled trit dot product fits.
func dotFixture(m, k int) ([]int8, []int8, []int32) {
	z, b := make([]int8, 2*k*(m/10)+2), make([]int8, k+2)
	z[0], z[len(z)-1], b[0], b[k+1] = -45, 88, 82, -37
	for j := range k {
		b[j+1] = int8((j*59+j/7*17+9)%256 - 128)
		if k == MaxInner {
			b[j+1] = -128
		}
	}
	dst := make([]int32, m)
	for i := 0; i < m; i += 10 {
		for j := range k {
			for r := range 2 {
				x := (i*71+j*17+r*128+j/243)%243 - 121
				if k == MaxInner {
					x = 121 * (2*r - 1)
				}
				s := 1
				if x < 0 {
					s = -1
				}
				z[1+i/10*2*k+16*(j/8)+8*r+j%8] = int8(-s * ((256*s*x + 121) / 243))
				// Translating into unsigned trits allows a single %3.
				value := x + 121
				for d := 4; d >= 0; d-- {
					dst[i+2*d+r] += int32(value%3-1) * int32(b[j+1])
					value /= 3
				}
			}
		}
	}
	return z, b, dst
}

func TestDotNative(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("requires DotProd")
	}
	for _, tc := range [][2]int{{10, 128}, {20, 128}, {30, 128}, {50, 128},
		{10, 256}, {20, 256}, {30, 384}, {40, 512}, {50, 1024}, {60, 1024}, {70, 256},
		{4090, 128}, {500, 1024}, {10, MaxInner}, {20, MaxInner}} {
		m, k := tc[0], tc[1]
		z, b, want := dotFixture(m, k)
		origZ, origB := slices.Clone(z), slices.Clone(b)
		dst := make([]int32, m+2)
		dst[0], dst[m+1] = 1<<30, -1<<30
		if !dotBlocks(dst[1:m+1], z[1:len(z)-1], b[1:k+1], m, k) {
			t.Fatal("skipped native", m, k)
		}
		if !slices.Equal(dst[1:m+1], want) || !slices.Equal(z, origZ) || !slices.Equal(b, origB) ||
			dst[0] != 1<<30 || dst[m+1] != -1<<30 {
			t.Fatalf("m=%d k=%d got=%v want=%v", m, k, dst[1:m+1], want)
		}
	}
}

// Include every remainder and a nonconstant long RHS. The last partial
// panel has to add back every 128-column chunk, whereas a whole block
// recovers the carries once at the end.
func TestDotMixedTail(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("requires DotProd")
	}
	for _, k := range []int{128, 384, 1024, 4096} {
		b := make([]int8, k)
		for i := range b {
			b[i] = int8(133*i - 128 + i/1021)
		}
		for m := 9; m <= 31; m++ {
			a := make([]int8, m*k)
			want, got := make([]int32, m), make([]int32, m)
			for i := range m {
				for j := range k {
					x := int8((i*7+j/13+i*j/61+j/8)%3 - 1)
					a[i*k+j] = x
					want[i] += int32(x) * int32(b[j])
				}
			}
			p, err := Pack(a, m, k)
			if err != nil || p.Mul1(got, b) != nil || !slices.Equal(got, want) {
				t.Fatal(m, k, err, got, want)
			}
		}
	}
}

// A sparse RHS detects treating the odd and even octets as consecutive
// inner positions, or duplicating the wrong group at a loop boundary.
func TestDotPositions(t *testing.T) {
	if !cpu.ARM64.HasASIMDDP {
		t.Skip("requires DotProd")
	}
	for _, k := range []int{128, 256} {
		const m = 30
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8(((i*7+(i>>2)*13+i/k*23)%47)%3) - 1
		}
		z, b := make([]int8, m/5*k), make([]int8, k)
		if !packGo(z, a, m, k) {
			t.Fatal("test trit")
		}
		var dst [m]int32
		for j := range k {
			b[j] = -128
			if j&1 != 0 {
				b[j] = 127
			}
			if !dotBlocks(dst[:], z, b, m, k) {
				t.Fatal("skipped native")
			}
			for i, v := range dst {
				if v != int32(a[i*k+j])*int32(b[j]) {
					t.Fatal(i, j, k, v)
				}
			}
			b[j] = 0
		}
	}
}
