//go:build !armprobe

package indexpanel

import (
	"bytes"
	"testing"
)

func TestLocalM2Cutoffs(t *testing.T) {
	// The shortest arc has 24 places, from 114 to 9 inclusive.
	row := []byte{0, 2, 3, 4, 6, 7, 9, 114, 115, 116, 117, 118, 119, 122, 125, 127}
	for _, tc := range []struct {
		m    int
		want string
	}{{1, "shape4"}, {448, "shape4"}, {449, "win6"}, {4608, "win6"},
		{4609, "rank6"}, {10944, "rank6"}, {10945, "rank5"}} {
		cols := bytes.Repeat(row, tc.m)
		p, err := PackLocalM2(cols, tc.m, 128, 16)
		if err != nil {
			t.Fatal(tc, err)
		}
		var name string
		switch v := p.(type) {
		case *Shapes:
			name = "shape4"
		case *Window:
			if v.Bytes() == 6*tc.m {
				name = "win6"
			}
		case *Fold:
			if v.Bytes() == 6*tc.m && v.WorkLen4()*4 == 19096 {
				name = "rank6"
			}
		case *Offsets:
			if v.mode == Rank5 {
				name = "rank5"
			}
		}
		if name != tc.want {
			t.Fatalf("m=%d: got %q, want %q", tc.m, name, tc.want)
		}
		checkLocalProduct(t, name, p, cols, tc.m)
		cols[len(cols)-9]-- // Extend the last arc by one at its start.
		if q, err := PackLocalM2(cols, tc.m, 128, 16); err != ErrShape || q != nil {
			t.Fatal("accepted nonlocal row", tc)
		}
	}
	for _, m := range []int{-1, 0, 1, 449, 4609, 10945} {
		if q, err := PackLocalM2(nil, m, 128, 16); err != ErrShape || q != nil {
			t.Fatal("accepted missing positions", m)
		}
	}
}
