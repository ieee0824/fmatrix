package main

import (
	"flag"
	"fmt"
	"os"
)

// Individual h runs only exclude minimal counterexamples of that h.
// See README.md for the separate prerequisite on the previous blue count.
func main() {
	red := flag.Int("red", 8, "number of red points (3..9)")
	blue := flag.Int("blue", -1, "number of blue points (default: one beyond the fan bound)")
	surplus := flag.Int("q", 3, "edges in excess of a tree")
	hmin := flag.Int("from", 0, "first possible number of retained blue anchors")
	hmax := flag.Int("to", -1, "last possible number of retained blue anchors")
	e0 := flag.Int("emin", 0, "first number of induced red edges")
	e1 := flag.Int("emax", -1, "last number of induced red edges")
	countOnly := flag.Bool("count", false, "count connected cores without looking for leaf allocations")
	noReduce := flag.Bool("all-leaves", false, "omit degree and colour-exchange leaf restrictions")
	flag.Parse()
	r, q := *red, *surplus
	if r < 3 || r > maxRed || q < 0 || q > bound-2*r+1 {
		panic("unsupported sizes")
	}
	budget := r - 1 + q
	if *blue == -1 {
		*blue = 1 + max(2*r-2+q, r+3*q)
	}
	if *hmax == -1 {
		*hmax = min(budget, *blue)
	}
	if *e1 == -1 {
		*e1 = budget
	}
	if *blue < 1 || *blue > r*(r-1)+1 || *hmin < 0 || *hmin > *hmax || *hmax > min(*blue, budget) ||
		*e0 < 0 || *e0 > *e1 || *e1 > budget || flag.NArg() != 0 {
		panic("bad limits")
	}
	fmt.Println("red_edges,blue_anchors,cores,headroom,nodes,survived,learned,heights,found")
	for k := min(*e1, budget-*hmin); k >= *e0; k-- {
		var data [bound + 1]counts
		var solved search
		e := enumerator{red: r, minBlue: *hmin, maxBlue: *hmax}
		e.visit = func(g *graph, n int) {
			s := &data[n-r]
			if *countOnly {
				s.Cores++
				return
			}
			if solved.graphPass(g, n, r, *blue, !*noReduce, s) {
				fmt.Fprintln(os.Stderr, "FEASIBLE", k, n-r, solved.witness())
				os.Exit(3)
			}
		}
		redGraphs(r, k, func(g *graph, autos []perm) { e.start(g, budget-k, autos) })
		for i := *hmin; i <= min(budget-k, *hmax); i++ {
			if i == 0 && k != budget {
				continue
			}
			v := data[i]
			fmt.Printf("%d,%d,%d,%d,%d,%d,%d,%d,%d\n", k, i, v.Cores, v.Headroom, v.Nodes, v.Survived, v.Learned, v.Heights, v.Found)
		}
		fmt.Fprintln(os.Stderr, "red edges", k, "layer prefixes", e.prefixes[r:])
	}
}
