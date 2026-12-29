package mixedrank

import (
	"fmatrix/internal/sumcases"
	"testing"
)

func TestCostLeavesRankOptimum(t *testing.T) {
	for _, s := range []int{2, 3} {
		u, b := s*s, s*s*s
		n, k := b*b, b-u
		d := Shape{n, n, b, b}
		h := b * (u*u + k)
		rowCost := b * (u*u*(2*b-u) + k*(2*b-1))
		alt := b*b*u*u + k*b*(3*b+u-2)
		lowerGreedy := b * u * u * (4*b - 3*u)
		a := sumcases.RankGap(s)
		greedy, w, err := Assign(a, d, Options{})
		if err != nil || w.Initial != h {
			t.Fatal(s, err, w, h)
		}
		_, fg, err := Compile(a, d, greedy)
		if err != nil || fg.Multiplies < lowerGreedy {
			t.Fatal("greedy", s, fg, lowerGreedy, err)
		}
		exact, w, err := Assign(a, d, Options{Mode: Exact})
		if err != nil || w.Augments != 0 || len(exact.Witness) != h {
			t.Fatal("rank solve", s, w, err)
		}

		x, z, err := Optimize(a, d, Options{Mode: Exact}, 2)
		if err != nil || z.StartCost != rowCost || z.StartRank != h || z.Cost > alt ||
			z.Cost >= rowCost || z.Rank <= h || z.FullUpper != alt {
			t.Fatal("price improvement", s, w, z, alt, err)
		}
		p, f, err := Compile(a, d, x)
		if err != nil || f.Multiplies != z.Cost || f.RankLower != h {
			t.Fatal("program", s, f, err)
		}
		checkField(t, p, d, a)
		t.Log("dimension", n, "greedy", fg.Multiplies, "best at min rank", rowCost, "cut", z.Cost, "bound", z.Lower, "rank", h, "to", z.Rank)
	}
}
