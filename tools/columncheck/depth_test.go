package main

import "testing"

func TestDepthCompleteness(t *testing.T) {
	var n, a, c int64
	for l := int64(1); l <= 31; l++ {
		total, cut, area := depthSweep(l)
		n += total
		c += cut
		a += area
	}
	if n != 6943 || c != 4873 || a != 37 {
		t.Fatalf("shapes=%d improvements=%d area=%d", n, c, a)
	}
}

func TestDepthExamples(t *testing.T) {
	for _, s := range [][5]int64{
		{599, 100, 298, 301, 224},
		{600, 100, 300, 300, 225},
		{505, 84, 0, 108, 0},
		{1440, 576, 0, 617, 0},
		{12, 2, 5, 7, 4},
		{3, 2, 1, 4, 2},
	} {
		p := depthPlan(s[0], s[1])
		if p.cut != s[2] || p.first != s[3] || p.second != s[4] {
			t.Fatalf("%v %+v", s, p)
		}
	}
	for n := int64(5); n <= 5000; n += 5 {
		if depthPlan(n, 2*n/5).cut != 0 {
			t.Fatalf("square %d", n)
		}
	}
}

func TestDepthRejectOverstatement(t *testing.T) {
	// A 3-band schedule with a smaller charge than 1/P.
	if depthAreas(12, 2, depthRate{num: 1, den: 2}) {
		t.Fatal("unsound bound")
	}
	for m := int64(2); m < 40; m++ {
		for l := (m + 6) / 7; l <= min(m, 31); l++ {
			v := depthPlan(m, l)
			if !depthAreas(m, l, v) {
				t.Fatalf("small-area check %d x %d", m, l)
			}
		}
	}
}
