package main

import (
	"bufio"
	"fmatrix/internal/indexpanel"
	"fmt"
)

func inspectFence(out *bufio.Writer, label string, a []int8, m, k int) {
	for _, name := range []string{"steps", "fence8", "fence"} {
		var p *indexpanel.TranslatePlan
		var r indexpanel.FenceSearch
		var err error
		if name == "steps" {
			p, r.StepSearch, err = indexpanel.PackSteps(a, m, k, -1)
			r.Path = "suffix"
			if r.Recognized {
				r.Path = "steps"
			}
		} else {
			budget := -1
			if name == "fence8" {
				budget = 8
			}
			p, r, err = indexpanel.PackFence(a, m, k, budget)
		}
		if err != nil {
			panic(err)
		}
		verify(label+" "+name, p, a, m, k)
		s := p.Stats()
		if r.Bytes != p.Bytes() || r.Adds != s.Adds {
			panic("fence cost")
		}
		fmt.Fprintf(out, "%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d\n",
			label, name, p.Bytes(), 4*p.WorkLen4(), s.Records, s.Literals, s.Reversed, s.Subtracted, s.Pairs, s.Raw, s.Adds, s.Reads, s.Longest,
			r.Lower, r.LowerAdds, r.Inspected, r.Capped, r.Path, r.Digits, r.Blocks, r.Tests, r.Parents, r.Extensions, r.Hits)
	}
}
