package main

import "testing"

func TestProgressions(t *testing.T) {
	original := map[int][2]int{3: {480, 1430}, 4: {1232, 3561}, 5: {1492, 3991}}
	for _, s := range joinedCases() {
		f := s.make()
		g := extract(f)
		if s.variant == "low" || s.variant == "full" {
			if detectProgression(g) != nil {
				t.Fatal(s.name(), "accidental progression")
			}
			continue
		}
		p := progressionPlan(g)
		if [2]int{p.mulCount, p.addCount} != original[s.base.arg] {
			t.Fatal(s.name(), p)
		}
		for _, n := range []int{1, 4} {
			queries(f, n).method("progression", p)
		}
		// Alter every term of the fitted expression, with the same
		// graph. The recognizer must refit the changes from T alone.
		b := g.Width
		for i := range b {
			for j := range b {
				v := int64(1 + j/2 + 11*(j%2) + 3*i)
				if i >= 3 && j%2 != 0 {
					v -= 6
				}
				if i == 2 && j == 5 {
					v += 13
				}
				g.Patterns[i*b+j] = v
			}
		}
		p2 := detectProgression(g)
		if p2 == nil || p2.bias != 11 || p2.step != 3 || p2.r != 4 {
			t.Fatal("refit", s.name())
		}
	}
}
