package tritvector

import (
	"slices"
	"testing"
)

func TestMul4Wide(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4, 5, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25, 35, 36, 37, 127, 509, 4095, 4096} {
		a, b := sample(m)
		p, err := Pack(a, m, 2048)
		if err != nil {
			t.Fatal(err)
		}
		for step := range 3 {
			if step == 1 {
				for i := range b {
					b[i] = -128
				}
			}
			if step == 2 {
				for i := range b {
					b[i] = int8(i*23 + 123)
				}
			}
			offset := 1 + step*7
			data := make([]byte, p.Bytes()+offset+1)
			copy(data[offset:], p.data)
			q := Plan{data: data[offset : len(data)-1 : len(data)-1]}
			right := make([]int8, 512+offset+1)
			copy(right[offset:], b)
			out := make([]int32, 4*m+2)
			out[0], out[len(out)-1] = 1<<30, -1<<30
			if err := q.Mul4Wide(out[1:len(out)-1], right[offset:offset+512]); err != nil {
				t.Fatal(err)
			}
			check(t, out[1:len(out)-1], reference(a, b))
			if !slices.Equal(q.data, p.data) || !slices.Equal(right[offset:offset+512], b) ||
				out[0] != 1<<30 || out[len(out)-1] != -1<<30 || data[offset-1]|data[len(data)-1] != 0 ||
				right[offset-1]|right[len(right)-1] != 0 {
				t.Fatal("guard", step, m)
			}
		}
	}
}

func TestMul4WideContract(t *testing.T) {
	a, b := sample(25)
	p, _ := Pack(a, 25, 4096)
	out := make([]int32, 101)
	for i := range out {
		out[i] = 501
	}
	guard := slices.Clone(out)
	for _, err := range []error{
		p.Mul4Wide(out, b), p.Mul4Wide(out[:99], b), p.Mul4Wide(out[:100], b[:511]), p.Mul4Wide(out[:100], make([]int8, 513)),
		(*Plan)(nil).Mul4Wide(nil, b), (&Plan{}).Mul4Wide(nil, b),
	} {
		if err != ErrShape || !slices.Equal(out, guard) {
			t.Fatal(err)
		}
	}
	if n := testing.AllocsPerRun(10, func() {
		if err := p.Mul4Wide(out[:100], b); err != nil {
			t.Fatal(err)
		}
	}); n != 0 {
		t.Fatal(n)
	}
}
