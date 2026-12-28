package tritduo

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"testing"
)

func fixture(m int) ([]int8, []int8) {
	a, b := make([]int8, 128*m), make([]int8, 256)
	state := uint32(0x76715f3)
	for i := range a {
		state = state*1664525 + 1013904223
		a[i] = int8((state>>8)%3) - 1
	}
	for j := range b {
		b[j] = int8(33*j - 128)
	}
	return a, b
}

func direct(a, b []int8, width int) []int32 {
	out := make([]int32, len(a)/128*width)
	for i := range len(a) / 128 {
		for k := range 128 {
			for j := range width {
				out[i*width+j] += int32(a[128*i+k]) * int32(b[width*k+j])
			}
		}
	}
	return out
}

func check(t *testing.T, a, b []int8) {
	t.Helper()
	checkLayout(t, a, b, false)
	checkLayout(t, a, b, true)
}

func checkLayout(t *testing.T, a, b []int8, balanced bool) {
	t.Helper()
	m, n := len(a)/128, len(b)/128
	savedA, savedB := slices.Clone(a), slices.Clone(b)
	build, layout, scalar := Pack, packGo, mulGo
	if balanced {
		build, layout, scalar = PackBalanced, packSignedGo, mulSignedGo
	}
	p, e := build(a, m)
	if e != nil || p.Bytes() != 32*m || p.BackingBytes() != p.Bytes() || p.WorkLen4() != 0 {
		t.Fatal("shape", m, n, e)
	}
	whole := m &^ 7
	exp := make([]byte, len(p.data))
	if !layout(exp, a, whole) || !slices.Equal(exp, p.data) {
		t.Fatal("packed", m, n)
	}
	ref := direct(a, b, n)
	guard := make([]int32, len(ref)+2)
	guard[0], guard[len(guard)-1] = 1<<30, -1<<30
	dst := guard[1 : len(guard)-1]
	if n == 1 {
		e = p.Mul1(dst, b)
	} else {
		e = p.Mul2(dst, b)
	}
	if e != nil {
		t.Fatal(e)
	}
	for i, y := range ref {
		if y != dst[i] {
			t.Fatalf("m=%d n=%d i=%d actual=%d expected=%d", m, n, i, dst[i], y)
		}
	}
	if !slices.Equal(savedA, a) || !slices.Equal(savedB, b) || !slices.Equal(exp, p.data) || guard[0] != 1<<30 || guard[len(guard)-1] != -1<<30 {
		t.Fatal("guard", m, n)
	}
	clear(dst[:whole*n])
	scalar(dst, p.data, b, whole, n)
	if !slices.Equal(ref, dst) {
		t.Fatal("portable", m, n)
	}
}

func TestDuo(t *testing.T) {
	for m := 1; m <= 65; m++ {
		a, b := fixture(m)
		check(t, a, b[:128])
		check(t, a, b)
	}
	for _, m := range []int{128, 255, 509, 1024, 4095, 4096} {
		a, b := fixture(m)
		for n := 1; n <= 2; n++ {
			check(t, a, b[:n*128])
		}
		for i := range a {
			a[i] = int8(i/128%3) - 1
		}
		for j := range b {
			b[j] = -128
		}
		check(t, a, b[:128])
		for j := range 128 {
			b[2*j+1] = 127
		}
		check(t, a, b)
	}
}

func TestAllTritGroups(t *testing.T) {
	// The eight-row kernel has the same physical grouping for both schemes.
	// Exhaust all four-digit combinations with an extreme constant RHS.
	a, b := fixture(8)
	for k := range 128 {
		b[2*k], b[2*k+1] = -128, 127
	}
	for pat := range 81 {
		for bit, x := 0, pat; bit < 4; bit, x = bit+1, x/3 {
			trit := int8(x%3 - 1)
			for k := range 128 {
				a[2*bit*128+k], a[(2*bit+1)*128+k] = trit, -trit
			}
		}
		check(t, a, b)
		check(t, a, b[:128])
	}
}

func TestDuoDigest(t *testing.T) {
	// The independent tools/trit_duo.py encoder produces this digest.
	h := sha256.New()
	for _, m := range []int{8, 16, 24, 32} {
		a, b := fixture(m)
		for _, build := range []func([]int8, int) (*Plan, error){Pack, PackBalanced} {
			p, err := build(a, m)
			if err != nil {
				t.Fatal(err)
			}
			h.Write(p.data)
			dst := make([]int32, 2*m)
			for n, run := range []func([]int32, []int8) error{p.Mul1, p.Mul2} {
				y := dst[:(n+1)*m]
				if err := run(y, b[:128*(n+1)]); err != nil {
					t.Fatal(err)
				}
				if err := binary.Write(h, binary.LittleEndian, y); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	if got := fmt.Sprintf("%x", h.Sum(nil)); got != "112bb3d040c6b81fe5f308c2763a3617ae22553c846339faf501f017e3e2bb15" {
		t.Fatal(got)
	}
}

func TestValidate(t *testing.T) {
	for _, build := range []func([]int8, int) (*Plan, error){Pack, PackBalanced} {
		validate(t, build)
	}
}

func validate(t *testing.T, build func([]int8, int) (*Plan, error)) {
	t.Helper()
	a, b := fixture(25)
	for _, m := range []int{0, 24, 4097} {
		if _, e := build(a, m); e != ErrShape {
			t.Fatal(e)
		}
	}
	for j := range a {
		v := a[j]
		a[j] = []int8{-128, -2, 2, 127}[j%4]
		if _, e := build(a, 25); e != ErrTrit {
			t.Fatal(j, e)
		}
		a[j] = v
	}
	p, e := build(a, 25)
	if e != nil {
		t.Fatal(e)
	}
	z := make([]int32, 50)
	if p.Mul1(z, b[:128]) != ErrShape || p.Mul1(z[:25], b) != ErrShape || p.Mul2(z[:25], b) != ErrShape || p.Mul2(z, b[:128]) != ErrShape || (*Plan)(nil).Mul1(nil, nil) != ErrShape || (&Plan{}).Mul2(nil, b) != ErrShape {
		t.Fatal("sizing")
	}
	if testing.AllocsPerRun(4, func() {
		if p.Mul1(z[:25], b[:128]) != nil || p.Mul2(z, b) != nil {
			t.Fatal("product")
		}
	}) != 0 {
		t.Fatal("allocation")
	}
}
