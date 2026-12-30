package main

import (
	"testing"

	"fmatrix/internal/single"
)

func TestMergeRoster(t *testing.T) {
	d := sample{"binary", "public", []int8{0, 1, 1, 0, 1, 0, 1, 1, 0, 0, 0, 0}, 3, 4, true}
	data := []sample{d, d}
	data[1].name = "second"
	for _, phase := range []string{"setup", "product"} {
		jobs := mergeJobs(data, phase)
		widths := []int{1, 4}
		if phase == "setup" {
			widths = []int{0}
		}
		if len(jobs) != len(data)*len(widths) {
			t.Fatal("jobs", len(jobs))
		}
		for i, job := range jobs {
			if job.M != 3 || job.K != 4 || job.N != widths[i%len(widths)] || job.Name != data[i/len(widths)].name || job.Group != "public" {
				t.Fatal(i, job.Name)
			}
			want := map[string]bool{}
			for _, name := range mergeRecipes(d) {
				if job.N > 0 || name != "dense" {
					want[name] = true
				}
			}
			if single.BLASSequence != nil {
				want["blas"] = true
			}
			if !want["waves"] || !want["tree"] || !want["bits"] || len(mergeRecipes(d)) != 24 {
				t.Fatal("bad controls", want)
			}
			for _, m := range job.Methods() {
				if !want[m.Name] || job.N == 0 && m.Cap < 1 {
					t.Fatal(job.Name, m.Name)
				}
				delete(want, m.Name)
				m.Run()
			}
			if len(want) != 0 {
				t.Fatal(want)
			}
		}
	}
}

func TestMergeFixedScratch(t *testing.T) {
	for _, fixed := range []bool{true, false} {
		q := batch{n: 4, b: make([]int64, 4*changes), out: make([]int64, 4), want: make([]int64, 4*changes)}
		q.method("probe", plan{words: 7, fixed: fixed, mul: func(z, b []int64, n int, w []int64) error {
			want := 7
			if !fixed {
				want *= n
			}
			if len(w) != want {
				t.Fatal(len(w), want)
			}
			clear(z)
			return nil
		}}).Run()
	}
}
