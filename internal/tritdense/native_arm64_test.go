//go:build !purego

package tritdense

import (
	"math/rand/v2"
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// The normal M2 dispatch uses SDOT for single-column panels. Also exercise
// its strided multi-column fallback explicitly, without changing CPU flags.
func TestNative(t *testing.T) {
	t.Log("ASIMD", cpu.ARM64.HasASIMD, "I8MM", cpu.ARM64.HasI8MM, "SDOT", cpu.ARM64.HasASIMDDP)
	r := rand.New(rand.NewPCG(13, 379))
	const m = 24
	for _, k := range []int{1, 7, 8, 9, 16, 17, 23, 24, 25, 63, 64, 65, 127, 128, 129, 256} {
		a := inputs(m*k, r)
		p, err := Pack(a, m, k)
		if err != nil {
			t.Fatal(err)
		}
		for cols := 1; cols <= 8; cols++ {
			for _, stride := range []int{cols, cols + 3, cols + 8} {
				b := inputs(k*stride, r)
				want := direct(a, b, m, k, stride)
				step := width(cols)
				size := p.pitch * step
				buf := make([]int8, size+2)
				for i := range buf {
					buf[i] = -117
				}
				right := buf[1 : size+1]
				packRight(right, b, k, stride, cols)
				if buf[0] != -117 || buf[size+1] != -117 {
					t.Fatal("right guard", k, stride, cols)
				}
				for h, v := range right {
					row := h/(step*8)*8 + h%8
					col := h / 8 % step
					var x int8
					if row < k && col < cols {
						x = b[row*stride+col]
					}
					if v != x {
						t.Fatal("transpose", k, stride, cols, h, v, x)
					}
				}
				const poison = 300000000
				for i := range want {
					if i%stride >= cols {
						want[i] = poison
					}
				}
				out := make([]int32, len(want)+2)
				dst := out[1 : len(out)-1]
				reset := func() {
					for i := range out {
						out[i] = poison
					}
				}
				check := func(name string) {
					t.Helper()
					if out[0] != poison || out[len(out)-1] != poison || !slices.Equal(want, dst) {
						t.Fatal(name, k, stride, cols)
					}
				}
				if cpu.ARM64.HasASIMDDP {
					reset()
					for col := range cols {
						dotNative(&dst[col], &p.data[0], &right[8*col], m/8, p.pitch/8, 4*stride, 8*step)
					}
					check("SDOT")
				}
				if cols >= 2 && cpu.ARM64.HasI8MM {
					reset()
					mmNative(&dst[0], &p.data[0], &right[0], m/8, p.pitch/8, 4*stride, cols)
					check("SMMLA")
				}
			}
		}
	}
}
