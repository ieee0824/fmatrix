package tritvector

import (
	"slices"
	"testing"
)

func threeInput(m int) ([]int8, []int8) {
	a, z := sample(m)
	b := make([]int8, 384)
	for j := range 128 {
		b[3*j], b[3*j+1], b[3*j+2] = z[4*j], z[4*j+2], z[4*j+3]
	}
	return a, b
}
func threeReference(a, b []int8) []int32 {
	d := make([]int32, 3*(len(a)/128))
	for i := range len(a) / 128 {
		for j, v := range a[128*i:][:128] {
			for col := range 3 {
				d[3*i+col] += int32(v) * int32(b[3*j+col])
			}
		}
	}
	return d
}

func TestMul3(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 15, 16, 17, 31, 33, 127, 128, 129, 509, 4095, 4096} {
		a, b := threeInput(m)
		p, err := Pack(a, m, 2048)
		if err != nil {
			t.Fatal(err)
		}
		packed := slices.Clone(p.data)
		for q := range 3 {
			if q == 1 {
				slices.Reverse(b)
			}
			if q == 2 {
				for i := range b {
					b[i] = -128
				}
			}
			expect := threeReference(a, b)
			input := slices.Clone(b)
			dst := make([]int32, 3*m)
			if err := p.Mul3(dst, b); err != nil || !slices.Equal(dst, expect) {
				t.Fatal(m, q, "result", err)
			}
			clear(dst)
			mul3Go(dst, p.data, b, m)
			if !slices.Equal(dst, expect) || !slices.Equal(input, b) || !slices.Equal(packed, p.data) {
				t.Fatal(m, q, "portable result or mutation")
			}
		}
	}
}

func TestMul3Contract(t *testing.T) {
	a, b := threeInput(17)
	p, _ := Pack(a, 17, 4096)
	out := make([]int32, 52)
	for i := range out {
		out[i] = 991
	}
	guard := slices.Clone(out)
	for _, err := range []error{
		p.Mul3(out, b), p.Mul3(out[:50], b), p.Mul3(out[:51], b[:383]), p.Mul3(out[:51], make([]int8, 385)),
		(*Plan)(nil).Mul3(nil, b), (&Plan{}).Mul3(nil, b),
	} {
		if err != ErrShape || !slices.Equal(out, guard) {
			t.Fatal(err)
		}
	}
	if n := testing.AllocsPerRun(10, func() {
		if err := p.Mul3(out[:51], b); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatal(n)
	}
}

func TestMul3Fields(t *testing.T) {
	_, b := threeInput(1)
	for _, sign := range []int8{-1, 1} {
		for j := range 128 {
			var a [3 * 128]int8
			a[j], a[128+127-j], a[256+j] = sign, -sign, -sign
			p, err := Pack(a[:], 3, 4096)
			if err != nil {
				t.Fatal(err)
			}
			var d [9]int32
			if p.Mul3(d[:], b) != nil || !slices.Equal(d[:], threeReference(a[:], b)) {
				t.Fatal("field", j, sign)
			}
		}
	}
}
