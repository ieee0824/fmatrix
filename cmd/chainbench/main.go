// Command chainbench times exact PMM1 products on one locked OS thread.
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"fmatrix/internal/single"
)

var rowPlans string

func main() {
	flag.StringVar(&rowPlans, "rowplans", "", "frozen row schedules for row-shared")
	input := flag.String("input", "", "single aligned PMM1 file")
	mode := flag.String("mode", "fresh", "fresh, first, rotate, core, issue, confirm, zip, cells, pairs, octets, frames, base8, contest, scans, rebase, raw, joint, scale, cut, share, price, offers, bag, mixbag, guard, cursor, row-order or row-shared")
	order := flag.Uint64("order", 1, "permutation seed")
	pairs := flag.Int("pairs", 6, "forward/reverse pairs")
	target := flag.Duration("target", 8*time.Millisecond, "batch target")
	probe := flag.Duration("probe", 3*time.Millisecond, "probe target")
	accelerate := flag.Bool("blas", false, "also use single-thread Accelerate with exact FP32 operands")
	check := flag.Bool("check", false, "verify all answers without timing")
	flag.Parse()
	if *input == "" || flag.NArg() != 0 || *pairs < 1 || *target <= 0 || *probe <= 0 ||
		(*mode != "fresh" && *mode != "first" && *mode != "rotate" && *mode != "core" && *mode != "issue" && *mode != "confirm" && *mode != "zip" && *mode != "cells" && *mode != "pairs" && *mode != "octets" && *mode != "frames" && *mode != "base8" && *mode != "contest" && *mode != "scans" && *mode != "rebase" && *mode != "raw" && *mode != "joint" && *mode != "scale" && *mode != "cut" && *mode != "share" && *mode != "price" && *mode != "offers" && *mode != "bag" && *mode != "mixbag" && *mode != "guard" && *mode != "cursor" && *mode != "row-order" && *mode != "row-shared") {
		flag.Usage()
		os.Exit(2)
	}
	raw, err := os.ReadFile(*input)
	if err != nil {
		panic(err)
	}
	p, err := decode(raw, *mode == "rotate")
	if err != nil {
		panic(err)
	}
	name := strings.TrimSuffix(filepath.Base(*input), ".pmm1")
	defer single.Start()()
	trials := methods(p, *mode, *accelerate)
	byName := make(map[string]trial)
	var all []single.Method
	for _, t := range trials {
		t.check()
		all = append(all, t.method)
		byName[t.method.Name] = t
	}
	if *check {
		fmt.Printf("%s %s %d %d %d %d %s %s\n", name, *mode, p.m, p.k, p.n, len(all), p.inputs, p.answer)
		if *mode == "octets" || *mode == "frames" || *mode == "base8" || *mode == "contest" || *mode == "scans" || *mode == "rebase" || *mode == "raw" || *mode == "joint" || *mode == "scale" || *mode == "cut" || *mode == "share" || *mode == "price" || *mode == "offers" || *mode == "bag" || *mode == "mixbag" || *mode == "guard" || *mode == "cursor" || *mode == "row-order" || *mode == "row-shared" {
			for _, t := range trials {
				fmt.Println(t.method.Name, t.left, t.work, t.groups, t.checksum)
			}
		}
		if *mode == "pairs" {
			for _, t := range trials {
				fmt.Println(t.method.Name, t.left, t.work, t.tags)
			}
		}
		if *mode == "cells" {
			for _, t := range trials {
				if t.codes != nil {
					fmt.Println(t.method.Name, t.groups, t.left, t.work, t.codes())
				}
			}
		}
		return
	}
	out := single.NewOutput(os.Stdout, "case", "mode", "order_seed", "m", "k", "n", "products",
		"inputs", "answer", "left_B", "work_B", "groups", "cap", "goarch")
	s := single.Schedule{Pairs: *pairs, Target: *target, Probe: *probe, Seed: *order}
	s.Run(all, func(r single.Sample) {
		t := byName[r.Method]
		out.Add(r, name, *mode, *order, p.m, p.k, p.n, p.count, p.inputs, p.answer, t.left, t.work, t.groups, t.method.Cap, runtime.GOARCH)
	})
	for _, t := range trials {
		t.check()
	}
	out.Flush()
}
