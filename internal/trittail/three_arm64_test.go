//go:build !purego && !armprobe

package trittail

import (
	"slices"
	"testing"

	"golang.org/x/sys/cpu"
)

// Exercise each supported kernel, even when automatic dispatch prefers
// another one. Odd m checks the final overlapping pair or packet.
func TestThreeNative(t *testing.T) {
	for _, tc := range []struct {
		name string
		on   bool
		minM int
		run  func(*int32, *byte, *int8, *int8, int, int)
	}{
		{"mm", cpu.ARM64.HasI8MM, 2, threeMM},
		{"dot", cpu.ARM64.HasASIMDDP, 1, threeDot},
		{"neon", true, 1, threeWide},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.on {
				t.Skip("CPU extension not present")
			}
			for k := 1; k <= 127; k++ {
				for _, m := range []int{1, 2, 3, 7, 8, 9, 32, 33} {
					if m < tc.minM {
						continue
					}
					a, _ := samples(m, k)
					p, err := PackDirect(a, m, k, 2048)
					if err != nil {
						t.Fatal(err)
					}
					offset := 1 + (k+m)%15
					l := make([]byte, offset+len(p.data))
					copy(l[offset:], p.data)
					b := make([]int8, offset+3*k)
					for j := range b {
						b[j] = int8(187*j - 128)
					}
					want, out := make([]int32, 3*m), make([]int32, 3*m+2)
					const guard = 0x137fa921
					out[0], out[len(out)-1] = guard, guard
					p.scalarThree(want, b[offset:])
					var tail [192]int8
					prepareThree(b[offset:], p.groups, &tail)
					tc.run(&out[1], &l[offset], &b[offset], &tail[0], m, p.groups)
					if !slices.Equal(out[1:len(out)-1], want) || out[0] != guard || out[len(out)-1] != guard {
						t.Fatalf("k=%d m=%d got %v want %v", k, m, out, want)
					}
				}
			}
		})
	}
}

func TestThreeNarrow(t *testing.T) {
	for k := 1; k <= 8; k++ {
		for m := 8; m <= 47; m++ {
			a, b := samples(m, k)
			for i := range b {
				b[i] = int8(83*i - 128)
			}
			for i := range m {
				for j := range k {
					a[i*k+j] = int8((i/powers[j%5])%3) - 1
				}
			}
			for _, prepare := range []func([]int8, int, int, int) (*Plan, error){Pack, PackDirect} {
				p, err := prepare(a, m, k, 2048)
				if err != nil {
					t.Fatal(err)
				}
				checkThree(t, p, a, b[:3*k])
			}
		}
	}
}
