// Rowstudy plans one-pass row differences offline, reading one JSON
// matrix per record. It never uses values from the right operand.
package main

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"os"
	"runtime"

	"fmatrix/internal/roworder"
)

type input struct {
	Name string
	Rows [][]uint16
}
type output struct {
	Name                 string
	Groups, Edges, Empty int
	Candidates, Probes   int64
	Fixed, Span          roworder.Plan
	Study                roworder.Report
	Natural, Ordered     roworder.Priced
}

type balanceResult struct {
	Name  string
	Exact bool
	Plan  roworder.Plan
}

func main() {
	rounds := flag.Int("rounds", 96, "rounds of degree pricing")
	size := flag.Int("exact", 14, "largest component for subset DP")
	balance := flag.Int("balance", 0, "only solve 2R+L for components up to this size (1..18)")
	flag.Parse()
	if *balance < 0 || *balance > 18 {
		log.Fatal("invalid balance limit")
	}
	runtime.GOMAXPROCS(1)
	dec := json.NewDecoder(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for {
		var x input
		if err := dec.Decode(&x); err == io.EOF {
			return
		} else if err != nil {
			log.Fatal(err)
		}
		g := roworder.Build(x.Rows)
		if *balance > 0 {
			p, ok := g.BalancedExact(*balance)
			if err := enc.Encode(balanceResult{x.Name, ok, p}); err != nil {
				log.Fatal(err)
			}
			continue
		}
		y := output{
			Name: x.Name, Groups: len(g.Groups), Edges: len(g.Edges), Empty: len(g.Empty),
			Candidates: g.Candidates, Probes: g.Probes,
			Fixed: roworder.Fixed(x.Rows, nil, false),
			Span:  roworder.Fixed(x.Rows, nil, true),
			Study: g.Optimize(x.Rows, *rounds, *size),
		}
		y.Natural, y.Ordered, _ = roworder.TuneARM(x.Rows, y.Study.Plan)
		if err := enc.Encode(y); err != nil {
			log.Fatal(err)
		}
	}
}
