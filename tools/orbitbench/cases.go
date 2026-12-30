package main

import (
	"fmt"
	"strings"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/matrixcases"
	"fmatrix/internal/single"
)

// Clocks and the choice of a right-hand side are not used in
// generating, shuffling, grouping or compressing a left matrix.
type instance struct {
	matrixcases.Matrix
	cohort string
	q      int
	basis  []int64
}

type fixture struct {
	name, family, cohort string
	m, k                 int
	load                 func() instance
}

func cases(set, dir string) []fixture {
	var out []fixture
	wants := func(k string) bool { return set == k || set == "all" }
	add := func(cohort string, list []matrixcases.Spec) {
		for _, s := range list {
			out = append(out, fixture{s.Name, s.Family, cohort, s.M, s.K, func() instance {
				a, e := s.Load()
				must(e)
				return instance{Matrix: a, cohort: cohort}
			}})
		}
	}
	if wants("synthetic") {
		add("synthetic", matrixcases.Orbit())
	}
	if wants("public") {
		p, e := matrixcases.Public(dir)
		must(e)
		add("public", p)
	}
	if wants("weights") {
		add("weights", matrixcases.Weights())
	}
	if wants("parity") {
		for _, d := range []int{32, 64, 128, 256} {
			out = append(out, fixture{fmt.Sprintf("parity-%d", d), "parity", "parity", 2*d + 7, d, func() instance {
				return instance{Matrix: matrixcases.ParityDrift(d), cohort: "parity"}
			}})
		}
	}
	if wants("basis") {
		for _, q := range []int{4, 8, 12, 16} {
			for edits := range 2 {
				d := q * q
				name := fmt.Sprintf("basis-%d-e%d", d, edits)
				out = append(out, fixture{name, "basis", "basis", d, d, func() instance {
					a, b, l := matrixcases.BasisGrid(q, edits != 0)
					x := matrixcases.Matrix{Name: name, Family: "basis", M: d, K: d, A: a, Labels: l}
					return instance{Matrix: x, cohort: "basis", q: q, basis: b}
				}})
			}
		}
	}
	if len(out) == 0 {
		panic("unknown set")
	}
	return out
}

// Time all products. For construction use the same controls on an
// explicit cross-section instead of silently dropping slow trials.
func timedSetup(f fixture) bool {
	switch f.cohort {
	case "basis":
		return f.m == 64 || f.m == 256
	case "parity":
		return f.k == 64 || f.k == 256
	case "weights":
		return f.name == "digits-head" || f.name == "digits-q11"
	case "public":
		return f.name == "corpus-uci-tic" || f.name == "corpus-uci-balance"
	case "synthetic":
		if f.family == "control" {
			return f.k == 128
		}
		if f.m == f.k {
			return (f.k == 128 || f.k == 512 || f.k == 1024) && (strings.HasSuffix(f.name, "-g1-e1") ||
				strings.HasSuffix(f.name, "-g4-e3") || f.k == 128)
		}
		return f.m == 384
	}
	return false
}

func jobs(cases []fixture, phase string) []benchpair.Job {
	var out []benchpair.Job
	for _, s := range cases {
		widths := []int{1, 4}
		if phase == "setup" {
			if !timedSetup(s) {
				continue
			}
			widths = []int{0}
		} else if phase != "product" {
			panic("unknown phase")
		}
		for _, width := range widths {
			out = append(out, benchpair.Job{
				Name: s.name, Group: s.family, M: s.m, K: s.k, N: width,
				Methods: func() []single.Method { return methods(s.load(), width) },
			})
		}
	}
	return out
}
