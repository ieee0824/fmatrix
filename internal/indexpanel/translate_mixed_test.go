package indexpanel

import (
	"slices"
	"testing"
)

// In the two residue classes one correction is a single subtraction
// of column 127 (encoded as byte 255). The other is a first-row anchor.
// A reverse read ends at parent zero after a bulk and three tail rows.
func TestShiftMixed(t *testing.T) {
	for c := 0; c <= 1; c++ {
		x := make([]shiftMask, 18)
		for i := 0; i < 9; i++ {
			x[i] = shiftMask{1 << i, 3 << 62}
			x[9+i][0] = 1 << (8 - i)
			if i%2 == c {
				x[9+i][1] = 1 << 62
			}
		}
		checkShiftMatches(t, x)
		checkShiftOptimal(t, x)
		checkShiftAlternating(t, x)
		stats := checkShiftResult(t, x, 128)
		s := stats[TranslateCount]
		if s.Records != 10 || s.Reads != 9 || s.Adds != 38 || s.Pairs != 1 || s.Raw != 1 || s.Reversed != 1 {
			t.Fatal(c, s)
		}
		a := make([]int8, len(x)*128)
		for i, row := range x {
			for k := range 128 {
				a[i*128+k] = int8(row[k/64] >> (k % 64) & 1)
			}
		}
		p, err := PackTranslated(a, len(x), 128, TranslateCount)
		want := [][]byte{{158, 8, 0, 9, 0, 1, 255, 1, 7}, {166, 8, 0, 9, 0, 1, 8, 1, 255}}[c]
		if err != nil || p.Bytes() != 45 || !slices.Equal(p.code[36:], want) {
			t.Fatal(c, p, err)
		}
	}
}
