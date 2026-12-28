//go:build !arm64 || purego

package tritcarry

import "testing"

func TestNineStreamUnavailable(t *testing.T) {
	for _, n := range []int{1, 2} {
		for _, rows := range []int{18, 36} {
			if streamNine(nil, nil, nil, 54, 128, n, rows) {
				t.Fatal("unexpected hardware path", n, rows)
			}
		}
	}
}
