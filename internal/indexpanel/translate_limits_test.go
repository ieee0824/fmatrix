package indexpanel

import "testing"

// A record minimum need not minimize bytes over every valid source.
// The last pair repeats a previous pair exactly, but also differs from
// the earliest pair by eight columns. A window search can see both.
func TestShiftSourceTie(t *testing.T) {
	x := []shiftMask{{0}, {1}, {510}, {511}, {510}, {511}}
	checkShiftMatches(t, x)
	checkShiftAlternating(t, x)
	checkShiftOptimal(t, x)
	s := checkShiftResult(t, x, 9)
	_, r := shiftParse(x, TranslateCount)
	_, w := shiftParse(x, TranslateWindow)
	if s[TranslateCount].Records != 4 || s[TranslateWindow].Records != 4 ||
		w.size != 23 || w.adds != 13 || w.size > r.size {
		t.Fatalf("record-first=%v window=%v stats=%v", r, w, s)
	}
	t.Logf("record-first=%v window=%v", r, w)
}
