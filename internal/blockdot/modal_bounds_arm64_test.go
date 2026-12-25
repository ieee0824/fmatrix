//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"fmt"
	"slices"
	"testing"
)

func TestModalReadBounds(t *testing.T) {
	for _, k := range []int{3, 4, 7, 127, 128, 129, 255, 256, 257, 32769, 65536, 65537, 131071} {
		t.Run(fmt.Sprintf("k%d", k), func(t *testing.T) {
			const m = 9
			a := make([]int8, m*k)
			b := make([]int8, 4*k)
			for j := range k {
				for d := range 4 {
					b[j*4+d] = int8(j*7 + d - 128)
				}
				for i := 1; i < m; i++ {
					switch i {
					case 1:
						a[i*k+j] = -128
					case 2:
						a[i*k+j] = 127
					case 3:
						a[i*k+j] = 1
					case 4:
						a[i*k+j] = int8(j + 24)
					case 5:
						if j%2 == 0 {
							a[i*k+j] = 5
						}
					case 6:
						if j+1 < k {
							a[i*k+j] = -1
						} else {
							a[i*k+j] = 1
						}
					case 7:
						a[i*k+j] = int8(-1 - j%2)
					case 8:
						if j+1 == k {
							a[i*k+j] = -3
						}
					}
				}
			}
			want := modalWant(a, b, m, k)
			b = zipBounded(t, b)
			for _, rule := range []ModalRule{ModalBytes, ModalFour, ModalDirect} {
				p, err := PackModal4(a, m, k, rule)
				if err != nil {
					t.Fatal(err)
				}
				p.headers = zipBounded(t, p.headers)
				p.col = zipBounded(t, p.col)
				p.val = zipBounded(t, p.val)
				y := zipBounded(t, make([]int32, m*4))
				if p.Mul4(y, b, nil) != nil || !slices.Equal(y, want) {
					t.Fatal("guard", rule, y, want)
				}
			}
		})
	}
}
