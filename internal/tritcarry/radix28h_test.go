package tritcarry

import "testing"

func TestRadix28HInvalidWidth(t *testing.T) {
	for _, n := range []int{0, 3, 4} {
		for _, table := range []bool{false, true} {
			if stream28H(nil, nil, nil, 40, 128, n, table) {
				t.Fatal(n, table)
			}
		}
	}
}
