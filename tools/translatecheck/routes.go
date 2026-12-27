package main

import (
	"bufio"
	"fmatrix/internal/indexpanel"
	"fmt"
)

func inspectRoutes(out *bufio.Writer, label string, a []int8, m, k int) {
	for i, name := range []string{"octets", "front4", "carry", "both", "both8"} {
		order := indexpanel.SearchOrder(i)
		limit := -1
		if name == "both8" {
			order = indexpanel.SearchBoth
			limit = 8
		}
		p, r, err := indexpanel.PackRouted(a, m, k, order, limit)
		if err != nil {
			panic(err)
		}
		verify(label+" "+name, p, a, m, k)
		s := p.Stats()
		if r.Bytes != p.Bytes() || r.Adds != s.Adds {
			panic("routed cost")
		}
		fmt.Fprintf(out, "%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%s,%d,%d,%d,%d,%d,%d\n",
			label, name, p.Bytes(), 4*p.WorkLen4(), s.Records, s.Literals, s.Reversed, s.Subtracted, s.Pairs, s.Raw, s.Adds, s.Reads, s.Longest,
			r.Lower, r.LowerAdds, r.Inspected, r.Capped, r.Path, r.Digits, r.Blocks, r.Tests, r.Parents, r.Extensions, r.Hits)
	}
}
