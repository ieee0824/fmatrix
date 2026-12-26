//go:build !armprobe

// Rowfrontier compares two existing schedules to integer lower bounds.
// With -reconnect it attempts to improve uncertified orders. Neither
// timings nor external certificates are supplied to the planner.
package main

import (
	"encoding/json"
	"flag"
	"io"
	"log"
	"os"
	"runtime"

	"fmatrix/internal/rowfrontier"
	"fmatrix/internal/roworder"
)

type input struct {
	Name string
	Rows [][]uint16
}

type record struct {
	Name                    string
	Free, Tuned             rowfrontier.Cost
	Bounds                  rowfrontier.Report
	Plain, Integral, Priced string
	Plan                    *roworder.Plan `json:"Plan,omitempty"`
	Assignment              roworder.AssignmentBounds
	Acyclic                 *rowfrontier.Cost `json:"Acyclic,omitempty"`
	Guided, Random          *rowfrontier.Reconnection
	Repeat                  []compare `json:"Repeat,omitempty"`
}

type compare struct {
	Seed           uint64
	Guided, Random rowfrontier.Reconnection
}

func pick(b rowfrontier.Cost, free, tuned rowfrontier.Cost) string {
	switch b.Pick(tuned, free) {
	case 0:
		return "tuned"
	case 1:
		return "free"
	default:
		return "unresolved"
	}
}

func solve(x input, rounds, reconnect, seeds int, visits bool) record {
	g := roworder.Build(x.Rows)
	free := g.Optimize(x.Rows, 96, 14).Plan
	_, _, candidate := roworder.TuneARM(x.Rows, free)
	tuned := candidate.Plan
	a, b := rowfrontier.Count(x.Rows, free), rowfrontier.Count(x.Rows, tuned)
	upper := rowfrontier.Cost{Reads: min(a.Reads, b.Reads), Relaxed: min(a.Relaxed, b.Relaxed),
		Joint: min(a.Joint, b.Joint)}
	bounds := rowfrontier.Analyze(&g, upper, rounds)
	r := record{Name: x.Name, Free: a, Tuned: b, Bounds: bounds,
		Plain: pick(bounds.Plain, a, b), Integral: pick(bounds.Integral, a, b), Priced: pick(bounds.Priced, a, b)}
	// Independent assignment experiment. It cannot change which of the
	// original two plans qualified for the forest certificates.
	r.Assignment = g.JointAssignment()
	if r.Assignment.Cycles == 0 {
		cost := rowfrontier.Count(x.Rows, r.Assignment.Plan)
		r.Acyclic = &cost
		if !visits {
			r.Assignment.Plan = roworder.Plan{}
		}
	}
	if visits {
		switch r.Priced {
		case "free":
			r.Plan = &free
		case "tuned":
			r.Plan = &tuned
		}
	}
	if reconnect > 0 && r.Priced == "unresolved" {
		guided := rowfrontier.Reconnect(x.Rows, free, bounds.Priced, reconnect, true, 80)
		random := rowfrontier.Reconnect(x.Rows, free, bounds.Priced, reconnect, false, 80)
		if !visits {
			guided.Plan, random.Plan = roworder.Plan{}, roworder.Plan{}
		} else if guided.Certified {
			r.Plan = &guided.Plan
		}
		r.Guided, r.Random = &guided, &random
		for i := range seeds {
			s := compare{Seed: uint64(i)}
			s.Guided = rowfrontier.Reconnect(x.Rows, free, bounds.Priced, reconnect, true, s.Seed)
			s.Random = rowfrontier.Reconnect(x.Rows, free, bounds.Priced, reconnect, false, s.Seed)
			if !visits {
				s.Guided.Plan, s.Random.Plan = roworder.Plan{}, roworder.Plan{}
			}
			r.Repeat = append(r.Repeat, s)
		}
	}
	return r
}

func main() {
	rounds := flag.Int("rounds", 32, "additional price sweeps per objective (0..4096)")
	reconnect := flag.Int("reconnect", 0, "try this many eight-piece rearrangements if uncertified")
	seeds := flag.Int("seeds", 0, "run an additional paired sensitivity study on seeds 0 through n-1 (0..80)")
	visits := flag.Bool("visits", false, "include the certified visit stream when a plan qualifies")
	flag.Parse()
	if *rounds < 0 || *rounds > 4096 || *reconnect < 0 || *seeds < 0 || *seeds > 80 || (*seeds > 0 && *reconnect == 0) {
		log.Fatal("invalid search limit")
	}
	runtime.GOMAXPROCS(1)
	dec, enc := json.NewDecoder(os.Stdin), json.NewEncoder(os.Stdout)
	for {
		var x input
		if err := dec.Decode(&x); err == io.EOF {
			return
		} else if err != nil {
			log.Fatal(err)
		}
		if err := enc.Encode(solve(x, *rounds, *reconnect, *seeds, *visits)); err != nil {
			log.Fatal(err)
		}
	}
}
