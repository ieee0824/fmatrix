//go:build statesprobe && !armprobe

package indexpanel

import "testing"

func TestStateFixed(t *testing.T) {
	a := []int8{0, 1, 0, 1, 1, 0, 0, 0, 1, 1, 1, 1}
	for _, v := range [][]byte{nil, {0}, {10}, {1, 3, 0, 0, 1}, {2, 2, 2, 0, 1, 2}, {2, 1, 1, 0, 1, 2},
		{1, 2, 0, 1}, {1, 3, 0, 1, 128}, {2, 0, 3, 0, 1, 2}, {1, 3, 0, 1, 3}} {
		if _, err := PackStateOrder(a, 4, 3, v, StateOptions{}); err != ErrShape {
			t.Fatal(v)
		}
	}
	for _, o := range []StateOptions{{}, {Sparse: true}, {Sparse: true, ByteRows: true}} {
		p, err := PackStateOrder(a, 4, 3, []byte{2, 2, 1, 0, 2, 1}, o)
		if err != nil {
			t.Fatal(err)
		}
		stateCheck(t, p, a)
	}
	x := make([]int8, 512*9)
	for i := range x {
		x[i] = int8(i / 9 >> (i % 9) & 1)
	}
	if _, err := PackStateOrder(x, 512, 9, []byte{1, 9, 0, 1, 2, 3, 4, 5, 6, 7, 8}, StateOptions{}); err != ErrShape {
		t.Fatal("cap")
	}
}
