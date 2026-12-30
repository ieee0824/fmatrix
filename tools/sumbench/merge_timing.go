package main

import (
	"os"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// Counts include generated and permuted controls. Timings use public originals.
func mergeJobs(data []sample, phase string) []benchpair.Job {
	check(changes == benchpair.Changes, "batch width")
	widths := []int{1, 4}
	if phase == "setup" {
		widths = []int{0}
	} else {
		check(phase == "product", "merge phase")
	}
	var jobs []benchpair.Job
	for _, d := range data {
		for _, n := range widths {
			jobs = append(jobs, benchpair.Job{Name: d.name, Group: d.group, M: d.m, K: d.k, N: n, Methods: func() []single.Method {
				return mergeMethods(d, n)
			}})
		}
	}
	return jobs
}

var keepMerge32 []float32

func mergeMethods(d sample, n int) []single.Method {
	var methods []single.Method
	if n == 0 {
		// Same int8 source for every conversion, including extraction of
		// sparse triples. Dense int8 uses the original data without setup.
		limit := min(128, max(1, (24<<20)/(len(d.a)*128)))
		for _, name := range mergeRecipes(d) {
			if name == "dense" {
				continue
			}
			methods = append(methods, single.Method{Name: name, Cap: limit, Run: func() { sink = mergePlan(d, name) }})
		}
		if single.BLASSequence != nil {
			methods = append(methods, single.Method{Name: "blas", Cap: limit, Run: func() {
				a := make([]float32, len(d.a))
				for i, x := range d.a {
					a[i] = float32(x)
				}
				keepMerge32 = a
			}})
		}
		return methods
	}
	q := queries(d, n)
	for _, name := range mergeRecipes(d) {
		methods = append(methods, q.method(name, mergePlan(d, name)))
	}
	if single.BLASSequence != nil {
		methods = append(methods, q.blas(d))
	}
	return methods
}

func mergeTime(dir, phase, health string, seed uint64, smoke bool) {
	check(health != "", "need -health for merge timings")
	jobs := mergeJobs(public(dir), phase)
	f, err := os.OpenFile(health, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	die(err)
	benchpair.RunMatched(os.Stdout, os.Stderr, f, jobs, seed, smoke, "tree")
	die(f.Close())
}
