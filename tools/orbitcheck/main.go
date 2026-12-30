// Command orbitcheck compares preprocessing candidates, retained
// bytes and arithmetic. There is no timer in this experiment.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"

	"fmatrix/internal/matrixcases"
	"fmatrix/orbit"
)

type trial struct {
	group, objective, search string
	groups                   int
	labels                   []int
	opt                      orbit.Options
}

func config(a matrixcases.Matrix, repeats, full int) []trial {
	var out []trial
	for _, q := range []string{"plain", "sign", "shift", "both", "groups", "wrong"} {
		g := 1
		var labels []int
		switch q {
		case "plain", "sign":
			g = 0
		case "groups", "wrong":
			g = 4
			labels = matrixcases.Labels(a, q == "wrong")
		}
		for _, price := range []orbit.Objective{orbit.Residual, orbit.Arithmetic} {
			objective := "residual"
			if price == orbit.Arithmetic {
				objective = "arithmetic"
			}
			add := func(mode orbit.Search, tag string, passes int, seed uint64) {
				out = append(out, trial{q, objective, tag, g, labels, orbit.Options{
					Search: mode, Passes: passes, Seed: seed, NoSigns: q == "plain" || q == "shift", Objective: price,
				}})
			}
			if a.K <= full {
				add(orbit.Exact, "all", 1, 0)
				add(orbit.SparseExact, "sparse", 1, 0)
			}
			// Fixed controls for the main comparison. The seed sweep is
			// restricted to the two model classes of interest.
			if q == "both" || q == "groups" {
				if a.K <= full {
					add(orbit.Complete, "chart", 1, 52101)
				}
				add(orbit.Neighbors, "near", 2, 52101)
				for j := range repeats {
					for _, count := range []int{1, 2, 8} {
						add(orbit.Refit, "refit", count, uint64(52101+j))
					}
				}
			} else {
				add(orbit.Refit, "refit", 2, 52101)
			}
		}
	}
	return out
}

func assert(err error) {
	if err != nil {
		panic(err)
	}
}

func main() {
	set := flag.String("set", "synthetic", "synthetic, public, weights, or all")
	dir := flag.String("fixtures", "build/row-groups-inputs", "public fixture folder")
	only := flag.String("case", "", "optional case name")
	reps := flag.Int("repeats", 4, "independent seeds of each neighbor search")
	full := flag.Int("full", 256, "maximum column count for all-pairs methods")
	flag.Parse()
	if *reps < 1 || *full < 0 || flag.NArg() != 0 {
		panic("bad arguments")
	}
	var cases []matrixcases.Spec
	if *set == "synthetic" || *set == "all" {
		cases = append(cases, matrixcases.Orbit()...)
	}
	if *set == "public" || *set == "all" {
		more, e := matrixcases.Public(*dir)
		assert(e)
		cases = append(cases, more...)
	}
	if *set == "weights" || *set == "all" {
		cases = append(cases, matrixcases.Weights()...)
	}
	out := csv.NewWriter(os.Stdout)
	assert(out.Write([]string{"set", "case", "family", "rows", "cols", "nnz", "group", "objective", "search", "passes", "seed", "candidates", "weight", "price", "residuals", "offsets", "negative", "roots", "multiplications", "additions", "plan_B", "work1_B", "work4_B", "verified"}))
	checked := 0
	for _, s := range cases {
		if *only != "" && *only != s.Name {
			continue
		}
		a, e := s.Load()
		assert(e)
		report(out, a, config(a, *reps, *full))
		checked++
		out.Flush()
		assert(out.Error())
		fmt.Fprintln(os.Stderr, checked, "/", len(cases), s.Name)
	}
	if checked == 0 {
		panic("no matching input")
	}
}

func report(out *csv.Writer, a matrixcases.Matrix, jobs []trial) {
	m, k := a.M, a.K
	group := "synthetic"
	switch {
	case a.Family == "weights":
		group = "weights"
	case strings.HasPrefix(a.Name, "corpus-") || strings.HasPrefix(a.Name, "varied-"):
		group = "public"
	}
	nnz := 0
	for _, v := range a.A {
		if v != 0 {
			nnz++
		}
	}
	var rhs, want [2][]int64
	for i, width := range []int{1, 4} {
		rhs[i] = matrixcases.Inputs(k, width, 52177, false)
		want[i] = matrixcases.Product(a.A, rhs[i], m, k, width)
	}
	exact := map[[2]string]int{}
	last := map[[3]string]int{}
	it := strconv.Itoa
	for _, job := range jobs {
		opt := job.opt
		p, e := orbit.CompileGroups(a.A, m, k, job.labels, job.groups, opt)
		assert(e)
		s := p.Stats()
		prod, add := p.Operations()
		if s.Price > s.SearchWeight || s.Residuals > m*k || s.Offsets > job.groups*k {
			panic("invalid plan counts")
		}
		if opt.Objective == orbit.Arithmetic && (prod+add != s.Price || s.Price > 2*nnz) {
			panic("invalid arithmetic bound")
		}
		key := [2]string{job.group, job.objective}
		if opt.Search == orbit.Exact {
			exact[key] = s.Price
		}
		if opt.Search == orbit.SparseExact {
			v, ok := exact[key]
			if !ok || v != s.Price || s.Candidates < uint64(k) || s.Candidates > uint64(k)*uint64(k+1)/2 {
				panic("sparse search missed optimum")
			}
		}
		if opt.Search == orbit.Refit {
			key := [3]string{job.group, job.objective, strconv.FormatUint(opt.Seed, 10)}
			if prev, ok := last[key]; ok && s.Price > prev {
				panic("additional edges made re-fit worse")
			}
			last[key] = s.Price
		}
		if v, ok := exact[key]; ok && s.Price < v {
			panic("less than optimum")
		}
		if (opt.Search == orbit.Refit || opt.Search >= orbit.Exact) && s.Price != s.SearchWeight {
			panic("inexact fit")
		}
		for i, width := range []int{1, 4} {
			y := make([]int64, m*width)
			work := make([]int64, p.WorkLen(width))
			assert(p.Mul(y, rhs[i], width, work))
			if !slices.Equal(y, want[i]) {
				panic(fmt.Sprintf("incorrect %s %s %+v", a.Name, job.group, opt))
			}
		}
		assert(out.Write([]string{
			group, a.Name, a.Family, it(m), it(k), it(nnz), job.group, job.objective, job.search,
			it(opt.Passes), strconv.FormatUint(opt.Seed, 10), strconv.FormatUint(s.Candidates, 10),
			it(s.SearchWeight), it(s.Price), it(s.Residuals), it(s.Offsets), it(s.Negative), it(s.RootEdges),
			it(prod), it(add), strconv.FormatUint(p.RetainedBytes(), 10), it(p.WorkLen(1) * 8), it(p.WorkLen(4) * 8), it(m * 5),
		}))
	}
}
