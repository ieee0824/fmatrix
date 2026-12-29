package main

import "testing"

func TestParityInputs(t *testing.T) {
	names := make(map[string]bool)
	for _, s := range parityCases() {
		if names[s.name()] {
			t.Fatal(s)
		}
		names[s.name()] = true
		if s.k > 10 {
			continue
		}
		f, v := s.input()
		if f.limit != 127 || f.m != 1<<s.k || len(v.cols) != f.m || f.height < 1 || f.height > 1<<53/127 {
			t.Fatal(s)
		}
		for _, n := range []int{1, 4} {
			q := f.query(n)
			q.method("natural", v.natural())
			q.method("dense", dense(f.fixture))
		}
	}
	if len(names) != 19 {
		t.Fatal(len(names))
	}
}
