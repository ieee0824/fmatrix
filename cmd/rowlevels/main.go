// Rowlevels reads only the incidence rows of each synthetic problem.
// Its assignment does not receive the hierarchy or the analytic schedule.
package main

import (
	"encoding/json"
	"io"
	"log"
	"os"
	"runtime"

	"fmatrix/internal/roworder"
)

type request struct {
	Name string
	Rows [][]uint16
}

type result struct {
	Name               string
	Edges              int
	Candidates, Probes int64
	Assignment         roworder.AssignmentBounds
	Fixed              roworder.Plan
	Natural, Tuned     roworder.Priced
}

func main() {
	runtime.GOMAXPROCS(1)
	in, out := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var req request
		if err := in.Decode(&req); err == io.EOF {
			return
		} else if err != nil {
			log.Fatal(err)
		}
		g := roworder.Build(req.Rows)
		a := g.JointAssignment()
		if len(g.Groups) != len(req.Rows) || len(g.Edges) == 0 || a.Bidirectional != 0 || a.Cycles != 0 {
			log.Fatalf("%s: expected a nonempty acyclic graph of distinct rows", req.Name)
		}
		natural, _, tuned := roworder.TuneARM(req.Rows, a.Plan)
		if err := out.Encode(result{
			Name: req.Name, Edges: len(g.Edges), Candidates: g.Candidates, Probes: g.Probes,
			Assignment: a, Fixed: roworder.Fixed(req.Rows, nil, false), Natural: natural, Tuned: tuned,
		}); err != nil {
			log.Fatal(err)
		}
	}
}
