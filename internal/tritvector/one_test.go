package tritvector

import (
	"slices"
	"testing"
)

func oneReference(a, b []int8) []int32 {
	dst := make([]int32, len(a)/128)
	for i := range dst {
		for j, x := range b {
			dst[i] += int32(a[i*128+j]) * int32(x)
		}
	}
	return dst
}

func oneInput(m int) ([]int8, []int8) {
	a, _ := sample(m)
	b := make([]int8, 128)
	for j := range b {
		b[j] = int8(37*j - 128)
	}
	return a, b
}

func TestMul1(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 23, 31, 77, 128, 129, 257, 4095, 4096} {
		a, b := oneInput(m)
		for _, budget := range []int{2048, 4096} {
			p, err := Pack(a, m, budget)
			if err != nil {
				t.Fatal(err)
			}
			saved := slices.Clone(p.data)
			store := make([]int32, m+2)
			dst := store[1 : len(store)-1]
			store[0], store[m+1] = 1<<30, -1<<30
			var b4 [512]int8
			for q := range 4 {
				for j := range b {
					switch q {
					case 0:
						b[j] = int8(37*j - 128)
					case 1:
						b[j] = -128
					case 2:
						b[j] = 127
					case 3:
						b[j] = int8(17*j + 87)
					}
					b4[4*j+q] = b[j]
				}
				expect := oneReference(a, b)
				orig := slices.Clone(b)
				if err := p.Mul1(dst, b); err != nil {
					t.Fatal(m, err)
				}
				if !slices.Equal(expect, dst) {
					t.Fatal("Mul1", m, q)
				}
				clear(dst)
				mul1Go(dst, p.data, b, m)
				if !slices.Equal(expect, dst) {
					t.Fatal("scalar", m, q)
				}
				if !slices.Equal(saved, p.data) || !slices.Equal(orig, b) || store[0] != 1<<30 || store[m+1] != -1<<30 {
					t.Fatal("guard", m)
				}
			}
			dst4 := make([]int32, 4*m)
			if err := p.Mul4(dst4, b4[:], nil); err != nil {
				t.Fatal(err)
			}
			for k := range 4 {
				for j := range b {
					b[j] = b4[4*j+k]
				}
				if err := p.Mul1(dst, b); err != nil {
					t.Fatal(err)
				}
				for i, x := range dst {
					if x != dst4[4*i+k] {
						t.Fatal("shared input", m, i, k)
					}
				}
			}
		}
	}
}

func TestMul1Contract(t *testing.T) {
	a, b := oneInput(19)
	p, err := Pack(a, 19, 2048)
	if err != nil {
		t.Fatal(err)
	}
	dst := make([]int32, 20)
	long := make([]int8, 129)
	if p.Mul1(dst[:18], b) != ErrShape || p.Mul1(dst, b) != ErrShape || p.Mul1(dst[:19], b[:127]) != ErrShape || p.Mul1(dst[:19], long) != ErrShape || (*Plan)(nil).Mul1(dst, b) != ErrShape || (&Plan{}).Mul1(nil, b) != ErrShape {
		t.Fatal("shape")
	}
	if n := testing.AllocsPerRun(5, func() {
		if p.Mul1(dst[:19], b) != nil {
			t.Fatal("repeat")
		}
	}); n != 0 {
		t.Fatal(n)
	}
}
