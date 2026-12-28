//go:build !purego

package tritvector

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestMul3Native(t *testing.T) {
	for _, tc := range []struct {
		name string
		on   bool
		f    kernel
	}{
		{"mm", cpu.ARM64.HasI8MM, threeMM},
		{"dot", cpu.ARM64.HasASIMDDP, threeDot},
		{"neon", cpu.ARM64.HasASIMD, threeNEON},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.on {
				t.Skip("CPU feature not available")
			}
			for _, m := range []int{1, 2, 3, 4, 5, 7, 8, 9, 15, 16, 17, 127, 509, 4095, 4096} {
				a, b := threeInput(m)
				p, err := Pack(a, m, 4096)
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
							b[i] = int8(i*19 + 137)
						}
					}
					want := threeReference(a, b)
					offset := 1 + step*6
					data := make([]byte, len(p.data)+offset+1)
					copy(data[offset:], p.data)
					right := make([]int8, 384+offset+1)
					copy(right[offset:], b)
					out := make([]int32, 3*m+2)
					out[0], out[len(out)-1] = 1<<30, -1<<30
					tc.f(&out[1], &data[offset], &right[offset], m)
					if !slices.Equal(want, out[1:len(out)-1]) {
						for i, v := range want {
							if v != out[1+i] {
								t.Fatalf("m=%d pos=%d got=%d want=%d", m, i, out[1+i], v)
							}
						}
					}
					if !slices.Equal(data[offset:len(data)-1], p.data) || !slices.Equal(right[offset:len(right)-1], b) ||
						out[0] != 1<<30 || out[len(out)-1] != -1<<30 || data[offset-1]|data[len(data)-1] != 0 ||
						right[offset-1]|right[len(right)-1] != 0 {
						t.Fatal("guard", step, m)
					}
				}
			}
		})
	}
}

// Use the same 4096-row oracle for every prefix. Only a final unpaired
// row changes its representation, so replace that row before odd calls.
func TestMul3AllHeights(t *testing.T) {
	if !cpu.ARM64.HasASIMD {
		t.Skip("CPU feature not available")
	}
	a, b := threeInput(4096)
	want := threeReference(a, b)
	p, err := Pack(a, 4096, 2048)
	if err != nil {
		t.Fatal(err)
	}
	out := make([]int32, 3*4096+2)
	for m := 1; m <= 4096; m++ {
		q := Plan{data: p.data[: 32*m : 32*m]}
		last := q.data[32*(m-1):]
		var saved [32]byte
		if m%2 != 0 {
			copy(saved[:], last)
			if !packGo(last, a[128*(m-1):128*m], 1) {
				t.Fatal("odd row", m)
			}
		}
		out[0], out[3*m+1] = 1<<30, -1<<30
		err := q.Mul3(out[1:3*m+1], b)
		if m%2 != 0 {
			copy(last, saved[:])
		}
		if err != nil || !slices.Equal(out[1:3*m+1], want[:3*m]) || out[0] != 1<<30 || out[3*m+1] != -1<<30 {
			t.Fatal("prefix", m, err)
		}
	}
}
