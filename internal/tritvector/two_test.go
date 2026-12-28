package tritvector

import (
	"slices"
	"testing"
)

func twoInput(m int) ([]int8, []int8) {
	a, b := sample(m)
	right := make([]int8, 256)
	for i := range 128 {
		right[2*i], right[2*i+1] = b[4*i+2], b[4*i+3]
	}
	return a, right
}

func twoReference(a, b []int8) []int32 {
	dst := make([]int32, len(a)/64)
	for i := range len(a) / 128 {
		for j := range 128 {
			x := int32(a[128*i+j])
			dst[2*i] += x * int32(b[2*j])
			dst[2*i+1] += x * int32(b[2*j+1])
		}
	}
	return dst
}

func TestMul2(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 23, 31, 77, 128, 129, 257, 4095, 4096} {
		a, b := twoInput(m)
		p, e := Pack(a, m, 4096)
		if e != nil {
			t.Fatal(e)
		}
		left := slices.Clone(p.data)
		z := make([]int32, 2*m)
		extracted := make([]int32, m)
		col := make([]int8, 128)
		for q := range 2 {
			if q == 1 {
				for j := range 128 {
					b[2*j], b[2*j+1] = -128, 127
				}
			}
			orig := slices.Clone(b)
			ref := twoReference(a, b)
			if err := p.Mul2(z, b); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(z, ref) {
				t.Fatal("Mul2", m, q)
			}
			clear(z)
			mul2Go(z, p.data, b, m)
			if !slices.Equal(z, ref) {
				t.Fatal("scalar", m, q)
			}
			for k := range 2 {
				for j := range col {
					col[j] = b[2*j+k]
				}
				if e = p.Mul1(extracted, col); e != nil {
					t.Fatal(e)
				}
				for i, x := range extracted {
					if z[2*i+k] != x {
						t.Fatal("Mul1", m, q, i, k)
					}
				}
			}
			if !slices.Equal(orig, b) || !slices.Equal(left, p.data) {
				t.Fatal("mutation", m)
			}
		}
	}
}

func TestMul2Contract(t *testing.T) {
	a, b := twoInput(19)
	p, err := Pack(a, 19, 2048)
	if err != nil {
		t.Fatal(err)
	}
	dst := make([]int32, 39)
	long := make([]int8, 257)
	if p.Mul2(dst[:37], b) != ErrShape || p.Mul2(dst, b) != ErrShape || p.Mul2(dst[:38], b[:255]) != ErrShape || p.Mul2(dst[:38], long) != ErrShape || (*Plan)(nil).Mul2(dst, b) != ErrShape || (&Plan{}).Mul2(nil, b) != ErrShape {
		t.Fatal("shape")
	}
	if n := testing.AllocsPerRun(5, func() {
		if p.Mul2(dst[:38], b) != nil {
			t.Fatal("repeat")
		}
	}); n != 0 {
		t.Fatal(n)
	}
}
