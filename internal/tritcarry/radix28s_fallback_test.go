//go:build !arm64 || purego

package tritcarry

import "testing"

func TestStream28SUnavailable(t *testing.T) {
	for _, n := range []int{1, 2} {
		for _, rows := range []int{10, 30} {
			for _, table := range []bool{true, false} {
				if stream28S(nil, nil, nil, 50, 128, n, rows, table) {
					t.Fatal("unexpected hardware path", n, rows, table)
				}
			}
		}
	}
}
