package tritlane

import (
	"slices"
	"testing"
)

func checkRows(t *testing.T, a, b []int8) {
	t.Helper()
	m := len(a) / 128
	whole := m &^ 15
	savedA, savedB := slices.Clone(a), slices.Clone(b)
	p, err := PackRows(a, m)
	if err != nil || p.Bytes() != 32*m || p.BackingBytes() != 32*m || p.WorkLen4() != 0 {
		t.Fatal("size", m, err)
	}
	expected := make([]byte, len(p.data))
	if !encodeTilesGo(expected, a, whole) || !packGo(expected[whole*32:], a[whole*128:], m-whole) || !slices.Equal(expected, p.data) {
		t.Fatal("row pack", m)
	}
	guard := make([]int32, m+2)
	guard[0], guard[m+1] = 1<<30, -1<<30
	got := guard[1 : m+1]
	want := direct(a, b)
	if err = p.Mul1(got, b); err != nil {
		t.Fatal(m, err)
	}
	for i, x := range want {
		if got[i] != x {
			t.Fatalf("m=%d row=%d got=%d want=%d", m, i, got[i], x)
		}
	}
	if guard[0] != 1<<30 || guard[m+1] != -1<<30 || !slices.Equal(savedA, a) || !slices.Equal(savedB, b) || !slices.Equal(expected, p.data) {
		t.Fatal("guard", m)
	}
	clear(got)
	multiplyTilesGo(got, p.data, b, whole)
	mulGo(got[whole:], p.data[whole*32:], b, m-whole)
	if !slices.Equal(got, want) {
		t.Fatal("portable", m)
	}
}

func TestRows(t *testing.T) {
	for m := 1; m <= 49; m++ {
		a, b := fixture(m)
		checkRows(t, a, b)
	}
	for _, m := range []int{128, 257, 509, 4095, 4096} {
		a, b := fixture(m)
		checkRows(t, a, b)
		// One common column at full scale exercises every sign of
		// every field, as well as a nonconstant last partial block.
		for j := range b {
			b[j] = -128
		}
		for i := range a {
			a[i] = int8((i/128)%3) - 1
		}
		checkRows(t, a, b)
		for j := range b {
			b[j] = 127
		}
		checkRows(t, a, b)
	}
	a, b := fixture(16)
	for code := range 81 {
		x := code
		for q := range 4 {
			for i := range 512 {
				a[512*q+i] = int8(x%3) - 1
			}
			x /= 3
		}
		for j := range b {
			b[j] = -128
		}
		checkRows(t, a, b)
	}
}

func TestRowsValidate(t *testing.T) {
	a, b := fixture(17)
	for _, m := range []int{0, 16, 4097} {
		if _, err := PackRows(a, m); err != ErrShape {
			t.Fatal(m, err)
		}
	}
	for i := range a {
		old := a[i]
		for _, v := range []int8{-128, -2, 2, 127} {
			a[i] = v
			if _, err := PackRows(a, 17); err != ErrTrit {
				t.Fatal(i, v, err)
			}
		}
		a[i] = old
	}
	p, e := PackRows(a, 17)
	if e != nil {
		t.Fatal(e)
	}
	z := make([]int32, 17)
	if (*Rows)(nil).Mul1(nil, nil) != ErrShape || (&Rows{}).Mul1(nil, b) != ErrShape || p.Mul1(z[:16], b) != ErrShape || p.Mul1(z, b[:127]) != ErrShape {
		t.Fatal("shape")
	}
	if testing.AllocsPerRun(4, func() {
		if p.Mul1(z, b) != nil {
			t.Fatal("mul")
		}
	}) != 0 {
		t.Fatal("allocation")
	}
}
