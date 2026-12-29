package main

import (
	"encoding/csv"
	"fmatrix/blockstar"
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmt"
	"os"
)

// A study has its own immutable input roster. Each measured setup
// starts at the dense input except for explicit "known" controls.
type studyCase struct {
	name, group string
	m           int
	make        func() studyInput
}

type studyInput struct {
	f              fixture
	product, known []recipe
	query          func(int) query
	metadata       []int
	oracles        map[string]bool
}

func (d studyInput) methods(n int) []single.Method {
	var ms []single.Method
	if n == 0 {
		limit := min(128, max(1, (24<<20)/(128*len(d.f.data))))
		for _, list := range [][]recipe{d.product, d.known} {
			for _, r := range list {
				if r.name == "dense" || r.name == "unit" || d.oracles[r.name] {
					continue
				}
				ms = append(ms, single.Method{Name: r.name, Cap: limit, Run: func() { keep = r.compile(d.f) }})
			}
		}
		if d.f.exact64 && single.DoubleSequence != nil {
			ms = append(ms, single.Method{Name: "blas", Cap: limit, Run: func() { keep64 = doubles(d.f.data) }})
		}
		return ms
	}
	q := d.query(n)
	for _, r := range d.product {
		ms = append(ms, q.method(r.name, r.compile(d.f)))
	}
	if d.f.exact64 && single.DoubleSequence != nil {
		ms = append(ms, q.blas(d.f))
	}
	return ms
}

func studyCounts(cases []studyCase, fields []string) {
	w := csv.NewWriter(os.Stdout)
	record := func(v ...any) {
		row := make([]string, len(v))
		for i, x := range v {
			row[i] = fmt.Sprint(x)
		}
		if e := w.Write(row); e != nil {
			panic(e)
		}
	}
	header := []string{"case", "group", "m", "k", "method", "multiplies", "adds", "retained_B", "work_B1", "work_B4", "known", "fp64"}
	if err := w.Write(append(header, fields...)); err != nil {
		panic(err)
	}
	for _, s := range cases {
		d := s.make()
		if len(d.metadata) != len(fields) || d.f.m != s.m {
			panic("study metadata")
		}
		qs := []query{d.query(1), d.query(4)}
		for i, list := range [][]recipe{d.product, d.known} {
			for _, r := range list {
				p := r.compile(d.f)
				for _, q := range qs {
					q.method(r.name, p)
				}
				marker := i
				if d.oracles[r.name] {
					marker = 2
				}
				row := []any{s.name, s.group, s.m, s.m, r.name, p.mulCount, p.addCount, p.bytes, 8 * p.work(1), 8 * p.work(4), marker, d.f.exact64}
				for _, x := range d.metadata {
					row = append(row, x)
				}
				record(row...)
			}
		}
		if d.f.exact64 && single.DoubleSequence != nil {
			for _, q := range qs {
				q.blas(d.f)
			}
		}
		w.Flush()
		if e := w.Error(); e != nil {
			panic(e)
		}
	}
}

func runStudy(cases []studyCase, fields []string, anchor, phase, health string, seed uint64, smoke bool) {
	if phase == "counts" {
		studyCounts(cases, fields)
		return
	}
	widths := []int{1, 4}
	if phase == "setup" {
		widths = []int{0}
	} else if phase != "product" {
		panic(phase)
	}
	var jobs []benchpair.Job
	for _, s := range cases {
		for _, n := range widths {
			jobs = append(jobs, benchpair.Job{Name: s.name, Group: s.group, M: s.m, K: s.m, N: n, Methods: func() []single.Method { return s.make().methods(n) }})
		}
	}
	log, e := os.OpenFile(health, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if e != nil {
		panic(e)
	}
	benchpair.RunMatched(os.Stdout, os.Stderr, log, jobs, seed, smoke, anchor)
	if e := log.Close(); e != nil {
		panic(e)
	}
}

func joinInput(s joinedSpec) studyInput {
	f := s.make()
	g := extract(f)
	_, cost, r := chainPlan(g)
	histo := [3]int{}
	for _, x := range cost.Boundary {
		histo[x]++
	}
	d := studyInput{f: f, query: func(n int) query { return queries(f, n) },
		metadata: []int{f.b, r, len(g.Blocks), histo[0], histo[1], histo[2]}}
	d.product = []recipe{{"dense", dense}, {"bsr", bsr}}
	for _, i := range []int{1, 2, 6} {
		d.product = append(d.product, recipe{labels[i], func(x fixture) plan { return stars(extract(x), rules[i]) }})
	}
	add := func(name string, compile func(blockstar.Grid) plan) {
		d.product = append(d.product, recipe{name, func(x fixture) plan { return compile(extract(x)) }})
		d.known = append(d.known, recipe{name + "-known", func(fixture) plan { return compile(g) }})
	}
	add("kron", func(v blockstar.Grid) plan { return bridgePlan(v, false) })
	add("stages", func(v blockstar.Grid) plan { p, _, _ := chainPlan(v); return p })
	if r < f.b {
		add("thin", func(v blockstar.Grid) plan { return bridgePlan(v, true) })
	}
	if s.variant == "original" || s.variant == "scales" {
		add("progression", progressionPlan)
	}
	d.known = append(d.known, recipe{"mixed-known", func(fixture) plan { return stars(g, blockstar.Mixed) }})
	return d
}
func runJoined(phase, health string, seed uint64, smoke bool) {
	var cases []studyCase
	for _, s := range joinedCases() {
		cases = append(cases, studyCase{s.name(), s.variant, s.base.dim(), func() studyInput { return joinInput(s) }})
	}
	runStudy(cases, []string{"tile", "rank", "edges", "at0", "at1", "at2"}, "stages", phase, health, seed, smoke)
}
