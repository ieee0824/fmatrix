package main

import "testing"

func TestLayerStudy(t *testing.T) {
	for _, s := range layerCases() {
		if s.size() > 300 {
			continue
		}
		d := s.study()
		for _, width := range []int{1, 4} {
			if len(d.methods(width)) < 6 {
				t.Fatal(s, width)
			}
		}
		if len(d.methods(0)) < 4 {
			t.Fatal(s)
		}
	}
}
