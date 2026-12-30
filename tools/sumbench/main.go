package main

import (
	"flag"
	"fmt"
	"math/rand/v2"
	"os"
	"time"

	"fmatrix/internal/single"
)

var sink plan

func setup(d sample) []single.Method {
	var methods []single.Method
	for _, name := range recipes(d) {
		if name == "dense" {
			continue
		} // no conversion
		f := func() { sink = compile(d, name) }
		// Limit allocation per batch. Timed preparation includes the
		// planner but does not allocate the user's output or multiplication
		// scratch. The schedule collects garbage between heavy batches.
		cap := max(1, min(32, (32<<20)/(len(d.a)*128)))
		if name == "bits" {
			cap = 128
		}
		methods = append(methods, single.Method{Name: name, Run: f, Cap: cap})
		if name == "rowsum" {
			methods = append(methods, single.Method{Name: "duplicate", Run: f, Cap: cap})
		}
	}
	return methods
}

func product(d sample, n int) []single.Method {
	q := queries(d, n)
	var methods []single.Method
	for _, name := range recipes(d) {
		p := compile(d, name)
		v := q.method(name, p)
		methods = append(methods, v)
		if name == "rowsum" {
			methods = append(methods, single.Method{Name: "duplicate", Run: v.Run})
		}
	}
	if single.BLASSequence != nil {
		methods = append(methods, q.blas(d))
	}
	return methods
}

type job struct {
	sample
	n int
}

func schedule(data []sample, phase string) []job {
	var js []job
	for _, d := range data {
		if phase == "setup" {
			switch d.name {
			case "grid-interleaved-64", "grid-grouped-32", "omit-256", "rectangles-128",
				"binary-sparse", "signed-uniform", "corpus-uci-mushroom", "corpus-mnist-3":
				js = append(js, job{d, 0})
			}
			continue
		}
		js = append(js, job{d, 1}, job{d, 4})
		switch d.group {
		case "grid", "omission", "control", "rectangles":
			js = append(js, job{d, 16})
		}
	}
	return js
}

func main() {
	dir := flag.String("fixtures", "build/row-groups-inputs", "directory of verified pmm1 inputs")
	set := flag.String("set", "generated", "generated, public or all")
	phase := flag.String("phase", "counts", "counts, setup or product")
	seed := flag.Uint64("seed", 8421, "permutation seed")
	quick := flag.Bool("smoke", false, "short schedule for checking the driver only")
	long := flag.Bool("long", false, "12 pairs, 50ms probes and batches; use the eight setup inputs")
	merge := flag.Bool("merge", false, "compare ordered merge trees, including shuffled public controls")
	tapes := flag.Bool("tapes", false, "compare executable formats for ordered and unrestricted sums")
	health := flag.String("health", "", "write load probes to a new file for merge or tape timings")
	band := flag.Bool("band", false, "count band search bounds and candidate costs")
	search := flag.String("search", "", "count tiers, rotations, excess, schedules, components, rounded, reverse, encoding, tapes, runs, stages, live, capacity, hierarchy or footprint")
	flag.Parse()
	defer single.Start()()
	if *tapes {
		check(!*merge && !*band && *search == "" && *set == "public", "use -tapes with -set public")
		if *phase == "counts" {
			tapeCounts(public(*dir))
		} else {
			tapeVariants.time(*dir, *phase, *health, *seed, *quick)
		}
		return
	}
	if *search != "" {
		check(!*merge && !*band && *phase == "counts", "use -search by itself for counts only")
		searchCounts(*search, mergeCountData(*set, *dir))
		return
	}
	if *band {
		check(!*merge && *phase == "counts", "use -band for counts only")
		bandCounts(mergeCountData(*set, *dir))
		return
	}
	if *merge {
		if *phase == "counts" {
			mergeCounts(mergeCountData(*set, *dir))
		} else {
			check(*set == "public", "merge timings require -set public")
			orderedVariants.time(*dir, *phase, *health, *seed, *quick)
		}
		return
	}
	var data []sample
	if *set == "generated" || *set == "all" {
		data = append(data, generated()...)
	}
	if *set == "public" || *set == "all" {
		data = append(data, public(*dir)...)
	}
	check(len(data) > 0, "select input set")
	if *phase == "counts" {
		counts(data)
		return
	}
	check(*phase == "product" || *phase == "setup", "unknown phase")
	cfg := single.Schedule{Pairs: 8, Target: 20 * time.Millisecond, Probe: 20 * time.Millisecond}
	js := schedule(data, *phase)
	if *long {
		cfg.Pairs, cfg.Target, cfg.Probe = 12, 50*time.Millisecond, 50*time.Millisecond
		if *phase == "product" {
			js = nil
			for _, sample := range schedule(data, "setup") {
				js = append(js, job{sample.sample, 1}, job{sample.sample, 4})
			}
		}
	}
	rng := rand.New(rand.NewPCG(*seed, 841))
	rng.Shuffle(len(js), func(i, j int) { js[i], js[j] = js[j], js[i] })
	if *quick {
		js = js[:min(2, len(js))]
		cfg.Pairs, cfg.Target, cfg.Probe = 2, time.Millisecond, time.Millisecond
	}
	w := single.NewOutput(os.Stdout, "phase", "series", "job", "case", "group", "m", "k", "n", "per_rep", "order_seed")
	for i, j := range js {
		fmt.Fprintln(os.Stderr, i+1, "/", len(js), j.name, j.n)
		cfg.Seed = rng.Uint64()
		var methods []single.Method
		count := changes
		if j.n == 0 {
			methods = setup(j.sample)
			count = 1
		} else {
			methods = product(j.sample, j.n)
		}
		cfg.Run(methods, func(s single.Sample) {
			w.Add(s, *phase, *seed, i, j.name, j.group, j.m, j.k, j.n, count, cfg.Seed)
		})
		w.Flush()
	}
}
