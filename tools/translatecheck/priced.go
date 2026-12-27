package main

import (
	"bufio"
	"fmt"

	"fmatrix/internal/indexpanel"
)

func inspectPriced(out *bufio.Writer, label string, a []int8, m, k int) {
	for _, opt := range []struct {
		name           string
		period, probes int
	}{{"probe0", 2, 0}, {"probe8", 2, 8}, {"probe64", 2, 64}, {"price1", 1, -1}, {"price2", 2, -1}} {
		p, r, e := indexpanel.PackPriced(a, m, k, opt.period, opt.probes)
		if e != nil {
			panic(e)
		}
		verify(label+" "+opt.name, p, a, m, k)
		s := p.Stats()
		if r.Bytes != p.Bytes() || r.Adds != s.Adds {
			panic("different price and serialization")
		}
		fmt.Fprintf(out, "%s,%s,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d,%d\n",
			label, opt.name, p.Bytes(), 4*p.WorkLen4(), s.Records, s.Literals, s.Reversed, s.Subtracted, s.Pairs, s.Raw, s.Adds, s.Reads, s.Longest,
			r.Lower, r.LowerAdds, r.Inspected, r.Capped)
	}
}
