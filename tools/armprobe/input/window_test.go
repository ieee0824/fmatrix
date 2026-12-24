package main

import (
	"bytes"
	"testing"

	"fmatrix/corner"
)

func TestWindowOracle(t *testing.T) {
	tests := 0
	for k, q := 1, 3; k <= 6; k, q = k+1, q*3 {
		left, right := make([]*corner.Matrix, q), make([]*corner.Matrix, q)
		for i := range q {
			v := make([]int32, k)
			for j, h := 0, i; j < k; j, h = j+1, h/3 {
				v[j] = int32(h%3) - 1
			}
			left[i] = must(corner.Pack(v, 1, k))
			right[i] = must(corner.Pack(v, k, 1))
		}
		for i, a := range left {
			for j, b := range right {
				w := windowOracle(a, b)
				s, c, err := corner.CountWindows(a, b, 3)
				got := directWindows{{s.Left, s.Right}}
				for u, v := range c {
					got[u+1] = [2]uint64{v.Left, v.Right}
				}
				if err != nil || *w != got {
					t.Fatal(k, i, j, *w, got, err)
				}
				tests++
			}
		}
	}
	if tests != 597870 {
		t.Fatal(tests)
	}
	for _, p := range pilot() {
		var regular, with bytes.Buffer
		if encode(&regular, p).Windows != nil || encodeInput(&with, p, true).Windows == nil || !bytes.Equal(regular.Bytes(), with.Bytes()) {
			t.Fatal(p.name)
		}
	}
}
