package main

import (
	"encoding/csv"
	"flag"
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmt"
	"os"
)

func counts(data []spec) {
	w := csv.NewWriter(os.Stdout)
	err := w.Write([]string{"case", "group", "m", "k", "tile", "method", "applies", "row_stars", "col_stars", "blocks", "types", "multiplies", "adds", "retained_B", "work_B_per_rhs", "fp64"})
	if err != nil {
		panic(err)
	}
	for _, s := range data {
		f := s.make()
		qs := []query{queries(f, 1), queries(f, 4)}
		for _, r := range recipes(f) {
			p := r.compile(f)
			for _, q := range qs {
				q.method(r.name, p)
			}
			z := p.stats

			fn := fmt.Sprint
			if err := w.Write([]string{s.name(), s.group, fn(f.m), fn(f.m), fn(f.b), r.name, fn(z.Applications()), fn(z.RowStars), fn(z.ColStars), fn(z.Blocks), fn(z.Kinds), fn(p.mulCount), fn(p.addCount), fn(p.bytes), fn(8 * p.words), fn(f.exact64)}); err != nil {
				panic(err)
			}
		}
		if f.exact64 && single.DoubleSequence != nil {
			for _, q := range qs {
				q.blas(f)
			}
		}
		w.Flush()
		if err := w.Error(); err != nil {
			panic(err)
		}
	}
}

func main() {
	suite := flag.String("suite", "blocks", "blocks, rank, hidden, joined, grid, parity, layer or exchange")
	health := flag.String("health", "", "reference windows for matched suites")
	phase := flag.String("phase", "counts", "counts, product or setup")
	seed := flag.Uint64("seed", 9701, "seed for job and method order")
	smoke := flag.Bool("smoke", false, "two short driver checks only")
	flag.Parse()
	defer single.Start()()
	if *suite == "exchange" {
		runExchanges(*phase, *health, *seed, *smoke)
		return
	}
	if *suite == "layer" {
		runLayers(*phase, *health, *seed, *smoke)
		return
	}
	if *suite == "parity" {
		runParity(*phase, *health, *seed, *smoke)
		return
	}
	if *suite == "grid" {
		runGrid(*phase, *health, *seed, *smoke)
		return
	}
	if *suite == "joined" {
		runJoined(*phase, *health, *seed, *smoke)
		return
	}
	if *suite == "hidden" {
		runHidden(*phase, *health, *seed, *smoke)
		return
	}
	if *suite == "rank" {
		runRank(*phase, *health, *seed, *smoke)
		return
	}
	if *suite != "blocks" {
		panic(*suite)
	}
	data := roster()
	if *phase == "counts" {
		counts(data)
		return
	}
	var jobs []benchpair.Job
	for _, s := range data {
		base := benchpair.Job{Name: s.name(), Group: s.group, M: s.dim(), K: s.dim()}
		switch *phase {
		case "product":
			for _, w := range []int{1, 4} {
				j := base
				j.N = w
				j.Methods = func() []single.Method { return products(s.make(), w) }
				jobs = append(jobs, j)
			}
		case "setup":
			base.Methods = func() []single.Method { return setup(s.make()) }
			jobs = append(jobs, base)
		default:
			panic(*phase)
		}
	}
	benchpair.Run(os.Stdout, os.Stderr, jobs, *seed, *smoke)
}
