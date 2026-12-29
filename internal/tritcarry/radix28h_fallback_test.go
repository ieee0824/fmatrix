//go:build !arm64 || purego

package tritcarry

import "testing"

// The public caller handles the portable product after a false return.
func TestRadix28HUnavailable(t *testing.T) {
	for _, n := range []int{1, 2} {
		for _, table := range []bool{false, true} {
			if stream28H(nil, nil, nil, 40, 128, n, table) {
				t.Fatal("unexpected hardware path", n, table)
			}
		}
	}
}
