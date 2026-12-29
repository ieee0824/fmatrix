package main

import (
	"slices"
	"testing"
)

func TestRecoveredFixtures(t *testing.T) {
	names := make(map[string]bool)
	for _, s := range gridCases() {
		if names[s.name()] {
			t.Fatal("duplicate name", s)
		}
		names[s.name()] = true
		if testing.Short() && s.order() > 256 || s.order() > 1024 {
			continue
		}
		truth := s.truth()
		input := s.input(truth)
		if s.family == "unique" {
			c := slices.Clone(input.data)
			for j, x := range c {
				c[j] = max(x, -x)
			}
			slices.Sort(c)
			if len(slices.Compact(c)) != input.m*input.m {
				t.Fatal("coefficient collision")
			}
		}
		for _, n := range []int{1, 4} {
			q := input.query(n)
			q.method("tensor", truth.program(false))
			q.method("implicit", truth.program(true))
			q.method("dense", dense(input.fixture))
		}
		t.Log(s.name(), input.height, input.limit)
	}
	if len(names) != 19 {
		t.Fatal(names)
	}
}
