package main

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"fmatrix/internal/matrixcases"
	"fmatrix/orbit"
)

func Example() {
	a := []int64{
		1, 11, 6,
		3, 13, 4,
		8, 18, 0,
		2, 12, 5,
	}
	p, err := orbit.Compile(a, 4, 3, orbit.Options{
		Objective: orbit.Arithmetic, Search: orbit.Refit, Passes: 2, Seed: 52101,
	})
	if err != nil {
		panic(err)
	}
	y := make([]int64, 4)
	if err = p.Mul(y, []int64{2, 3, 5}, 1, make([]int64, p.WorkLen(1))); err != nil {
		panic(err)
	}
	fmt.Println(y)
	// Output: [65 65 70 65]
}

func TestRoster(t *testing.T) {
	for _, d := range []int{8, 13} {
		a := matrixcases.Walk(16, d, 4, 1, true)
		jobs := config(a, 4, 8)
		want := 2 * (4 + 2*(1+4*3))
		if d == 8 {
			want += 2 * (6*2 + 2)
		}
		if len(jobs) != want {
			t.Fatal(d, len(jobs), want)
		}
		var buf bytes.Buffer
		w := csv.NewWriter(&buf)
		report(w, a, jobs)
		w.Flush()
		if e := w.Error(); e != nil {
			t.Fatal(e)
		}
		rr, e := csv.NewReader(&buf).ReadAll()
		if e != nil || len(rr) != want {
			t.Fatal(e)
		}
		distinct := map[string]bool{}
		for i, r := range rr {
			job := jobs[i]
			if len(r) != 24 || r[23] != "80" || !slices.Equal(r[6:11], []string{job.group, job.objective, job.search, strconv.Itoa(job.opt.Passes), strconv.FormatUint(job.opt.Seed, 10)}) {
				t.Fatal(r)
			}
			key := fmt.Sprint(r[6:11])
			if distinct[key] {
				t.Fatal(key)
			}
			distinct[key] = true
		}
	}
}

func TestAllZero(t *testing.T) {
	a := matrixcases.Matrix{Name: "zero", Family: "control", M: 4, K: 3, A: make([]int64, 12)}
	var buf bytes.Buffer
	out := csv.NewWriter(&buf)
	report(out, a, config(a, 1, 256))
	out.Flush()
	if err := out.Error(); err != nil {
		t.Fatal(err)
	}
	rr, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rr {
		if r[14] != "0" || r[15] != "0" || r[7] == "arithmetic" && r[19] != "0" {
			t.Fatal(r)
		}
	}
}
