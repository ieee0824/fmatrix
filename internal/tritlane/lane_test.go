package tritlane

import (
	"slices"
	"testing"
)

func fixture(m int) ([]int8, []int8) {
	a, b := make([]int8, 128*m), make([]int8, 128)
	state := uint32(0x7133b68)
	for i := range a {
		state = state*1664525 + 1013904223
		a[i] = int8((state>>8)%3) - 1
	}
	for j := range b {
		b[j] = int8(37*j - 128)
	}
	return a, b
}

func direct(a, b []int8) []int32 {
	out := make([]int32, len(a)/128)
	for i := range out {
		for j, v := range b {
			out[i] += int32(a[i*128+j]) * int32(v)
		}
	}
	return out
}

func check(t *testing.T, a, b []int8) {
	t.Helper()
	m := len(a) / 128
	savedA, savedB := slices.Clone(a), slices.Clone(b)
	p, err := Pack(a, m)
	if err != nil || p.Bytes() != 32*m || p.BackingBytes() != 32*m || p.WorkLen4() != 0 {
		t.Fatal(m, err)
	}
	expected := make([]byte, len(p.data))
	if !packGo(expected, a, m) || !slices.Equal(expected, p.data) {
		t.Fatal("pack", m)
	}
	r := make([]int32, m+2)
	r[0], r[m+1] = 1<<30, -1<<30
	dst := r[1 : m+1]
	want := direct(a, b)
	if err = p.Mul1(dst, b); err != nil {
		t.Fatal(m, err)
	}
	if !slices.Equal(want, dst) {
		for i, v := range want {
			if dst[i] != v {
				t.Fatalf("m=%d row=%d got=%d want=%d", m, i, dst[i], v)
			}
		}
	}
	clear(dst)
	if err = p.Mul1Dup(dst, b); err != nil || !slices.Equal(dst, want) {
		t.Fatal("broadcast", m, err)
	}
	if r[0] != 1<<30 || r[m+1] != -1<<30 || !slices.Equal(a, savedA) || !slices.Equal(b, savedB) || !slices.Equal(expected, p.data) {
		t.Fatal("guard", m)
	}
	clear(dst)
	mulGo(dst, p.data, b, m)
	if !slices.Equal(want, dst) {
		t.Fatal("portable", m)
	}
}

func TestProduct(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 23, 24, 25, 31, 137, 509, 4095, 4096} {
		a, b := fixture(m)
		check(t, a, b)
		for j := range b {
			b[j] = -128
		}
		for i := range a {
			a[i] = int8((i/128)%3) - 1
		}
		check(t, a, b)
		for j := range b {
			b[j] = 127
		}
		check(t, a, b)
	}
}

func TestAllFields(t *testing.T) {
	a, b := fixture(137)
	clear(a)
	for i := range 137 {
		a[128*i+i%128] = int8(1 - 2*(i&1))
	}
	check(t, a, b)
	for mask := range 81 {
		x := mask
		for q := range 4 {
			for j := range 32 {
				a[32*q+j] = int8(x%3) - 1
			}
			x /= 3
		}
		check(t, a[:128], b)
	}
}

func TestValidation(t *testing.T) {
	a, b := fixture(7)
	if _, e := Pack(a, 0); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := Pack(a, 6); e != ErrShape {
		t.Fatal(e)
	}
	if _, e := Pack(a, 4097); e != ErrShape {
		t.Fatal(e)
	}
	for j := range a {
		q := a[j]
		for _, x := range []int8{-128, -2, 2, 127} {
			a[j] = x
			if _, e := Pack(a, 7); e != ErrTrit {
				t.Fatal(j, x, e)
			}
		}
		a[j] = q
	}
	p, e := Pack(a, 7)
	if e != nil {
		t.Fatal(e)
	}
	out := make([]int32, 7)
	if (*Plan)(nil).Mul1(nil, nil) != ErrShape || (&Plan{}).Mul1(nil, b) != ErrShape || p.Mul1(out, b[:127]) != ErrShape || p.Mul1(out[:6], b) != ErrShape {
		t.Fatal("shape")
	}
	if testing.AllocsPerRun(4, func() {
		if p.Mul1(out, b) != nil || p.Mul1Dup(out, b) != nil {
			t.Fatal("mul")
		}
	}) != 0 {
		t.Fatal("allocation")
	}
}
