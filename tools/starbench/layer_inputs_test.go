package main

import (
	"math/bits"
	"slices"
	"testing"
)

func TestLayerInputs(t *testing.T) {
	cases := layerCases()
	if len(cases) != 25 {
		t.Fatal(len(cases))
	}
	for _, s := range cases {
		m := s.size()
		seen := make(map[layerBits]bool)
		var last layerBits
		for _, v := range s.masks() {
			if seen[v] || bits.OnesCount64(v[0])+bits.OnesCount64(v[1]) != s.r || last[1] > v[1] || last[1] == v[1] && last[0] > v[0] {
				t.Fatal(s, v)
			}
			seen[v] = true
			last = v
		}
		if m > 1000 {
			continue
		}
		f, z := s.input()
		g, twin := s.input()
		if !slices.Equal(f.data, g.data) || !slices.Equal(z.rows, twin.rows) || !slices.Equal(z.cols, twin.cols) {
			t.Fatal(s)
		}
		copies := 0
		for _, v := range z.cols {
			if v.row < 0 {
				copies++
			}
		}
		if copies != s.extra || f.m != m || len(f.data) != m*m {
			t.Fatal(s, copies, m)
		}
	}
}

func TestLayerControls(t *testing.T) {
	for _, s := range layerCases() {
		if s.size() > 1100 {
			continue
		}
		f, v := s.input()
		for _, width := range []int{1, 4} {
			q := f.query(width)
			q.method("stream", s.stream(v))
			if s.r > 2 && s.base == 2 {
				q.method("trim", s.trim(v))
			}
			if s.r > 2 && s.base >= 2 {
				q.method("cube", s.cube(v))
			}
		}
	}
}
