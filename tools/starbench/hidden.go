package main

import (
	"encoding/csv"
	"fmatrix/hierarchy"
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmatrix/internal/sumcases"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
)

func hiddenCases() []spec {
	var out []spec
	for _, b := range []int{6, 8, 12, 18, 24, 36, 64} {
		out = append(out, spec{"independent", b, 1})
	}
	for _, b := range []int{18, 36, 64} {
		out = append(out, spec{"wide", b, (b/2 - 1) / 3})
	}
	for _, d := range []int{6, 8} {
		for _, g := range []string{"deep", "again", "signed", "rotate"} {
			out = append(out, spec{g, d * d, d})
		}
	}
	return out
}
func (s spec) levels() int {
	switch s.group {
	case "independent", "wide":
		return 1
	case "deep", "again", "signed":
		return 2
	case "rotate":
		return 0
	}
	panic("unknown hierarchy")
}
func (s spec) hiddenOrder() ([]int, []int) {
	rng := rand.New(rand.NewPCG(137, uint64(s.dim())))
	return rng.Perm(s.dim()), rng.Perm(s.dim())
}

type hiddenInput struct {
	fixture
	height, limit int64
}

func (s spec) hidden() hiddenInput {
	m := s.dim()
	var a []int64
	switch s.group {
	case "independent", "wide":
		a = sumcases.HiddenRandom(s.b, s.arg, uint64(1000*s.b+s.arg))
	case "signed":
		a = sumcases.SignedHierarchy(s.arg)
	case "deep", "again", "rotate":
		a = sumcases.HiddenHierarchy(s.arg)
		if s.group == "rotate" {
			sumcases.RotateParity(a, m)
		}
		if s.group == "again" {
			rows, cols := s.hiddenOrder()
			t := make([]int64, len(a))
			for i, r := range rows {
				for j, c := range cols {
					t[i*m+j] = a[r*m+c]
				}
			}
			a = t
		}
	default:
		panic(s.group)
	}
	var height int64
	for i := range m {
		var sum int64
		for _, x := range a[i*m:][:m] {
			if x == math.MinInt64 || x == 0 {
				panic("unsupported coefficient")
			}
			if x < 0 {
				x = -x
			}
			if x > 1<<53-sum {
				panic("even signed units exceed exact binary64")
			}
			sum += x
		}
		height = max(height, sum)
	}
	bound := min(int64(127), int64(1<<53)/height)
	return hiddenInput{fixture{s, m, a, true}, height, bound}
}

func (f hiddenInput) query(n int) query {
	// Never use zero columns as a fast path. Limiting the magnitude
	// makes even all-positive dot products exact in the FP64 control.
	m := f.m
	x := make([]int64, benchpair.Changes*m*n)
	rng := rand.New(rand.NewPCG(13701, uint64(100*m+n)))
	for i := range x {
		v := rng.Int64N(f.limit) + 1
		if rng.IntN(2) == 0 {
			v = -v
		}
		x[i] = v
	}
	if f.group == "again" {
		_, cols := f.hiddenOrder()
		tmp := make([]int64, m*n)
		for k := range benchpair.Changes {
			v := x[k*m*n:][:m*n]
			copy(tmp, v)
			for i, j := range cols {
				copy(v[i*n:][:n], tmp[j*n:][:n])
			}
		}
	}
	return queryFrom(f.fixture, n, x)
}

// The largest examples use ±1 for the common exact BLAS inputs.
// This additional integer control uses no products at all. Rebuild
// sign lists inside the timer on each new right column.
func unitControl(f fixture) plan {
	p := dense(f)
	m, a := f.m, f.data
	p.fixedWork, p.words, p.mulCount = true, m, 0
	p.mul = func(y, x, work []int64, n int) {
		for q := range n {
			left, right := 0, m
			for j := range m {
				switch x[j*n+q] {
				case 1:
					work[left] = int64(j)
					left++
				case -1:
					right--
					work[right] = int64(j)
				default:
					panic("not a signed unit")
				}
			}
			for i := range m {
				row := a[i*m:][:m]
				s := row[work[0]]
				if left == 0 {
					s = -s
				}
				for _, j := range work[1:max(1, left)] {
					s += row[j]
				}
				for _, j := range work[max(1, left):m] {
					s -= row[j]
				}
				y[i*n+q] = s
			}
		}
	}
	return p
}

func (f hiddenInput) names(setup bool) []string {
	levels := f.levels()
	if setup {
		out := []string{"tree"}
		if levels > 0 {
			out = append(out, "known")
		}
		if levels == 2 {
			out = append(out, "shallow")
		}
		if f.m <= 1296 || f.group == "deep" {
			out = append(out, "votes")
		}
		return out
	}
	out := []string{"dense", "tree"}
	if f.limit == 1 {
		out = append(out, "unit")
	}
	if levels > 0 {
		out = append(out, "full")
	}
	if levels == 2 {
		out = append(out, "shallow", "shallow-full")
	}
	if f.group == "deep" || f.group == "again" {
		out = append(out, "reuse")
	}
	return out
}

func (f hiddenInput) compile(search hierarchy.Search, depth int) *hierarchy.Matrix {
	p, err := hierarchy.CompileWith(f.data, f.m, hierarchy.Options{Search: search, MaxDepth: depth})
	if err != nil {
		panic(err)
	}
	return p
}

type hiddenSet struct {
	f          hiddenInput
	p, shallow *hierarchy.Matrix
}

func (f hiddenInput) plans() hiddenSet {
	t := hiddenSet{f: f, p: f.compile(hierarchy.Minors, 0)}
	if t.p.Stats().Levels != f.levels() {
		panic(fmt.Sprintf("unexpected levels %s %+v", f.name(), t.p.Stats()))
	}
	if f.levels() == 2 {
		t.shallow = f.compile(hierarchy.Minors, 1)
		if t.shallow.Stats().Levels != 1 {
			panic("shallow levels")
		}
	}
	return t
}

func (t hiddenSet) program(name string) (plan, hierarchy.Stats) {
	p := t.p
	f := t.f
	switch name {
	case "dense":
		return dense(f.fixture), hierarchy.Stats{}
	case "unit":
		return unitControl(f.fixture), hierarchy.Stats{}
	case "tree":
	case "reuse":
		p = p.ReuseCorrections()
	case "shallow":
		p = t.shallow
	case "shallow-full":
		p = t.shallow.ExpandTransfers()
	case "full":
		p = p.ExpandTransfers()
	default:
		panic(name)
	}
	s := p.Stats()
	return plan{fixedWork: true, mul: func(y, x, w []int64, n int) {
		if err := p.Mul(y, x, n, w); err != nil {
			panic(err)
		}
	}, words: p.WorkLen(), mulCount: s.Multiplies, addCount: s.Additions, bytes: p.RetainedBytes()}, s
}

var keepHidden *hierarchy.Matrix

func (t hiddenSet) prepare(name string) *hierarchy.Matrix {
	f := t.f
	switch name {
	case "known":
		p, err := t.p.Refit(f.data)
		if err != nil {
			panic(err)
		}
		return p
	case "votes":
		return f.compile(hierarchy.Votes, 0)
	case "shallow":
		return f.compile(hierarchy.Minors, 1)
	case "tree":
		return f.compile(hierarchy.Minors, 0)
	default:
		panic(name)
	}
}

func (f hiddenInput) methods(n int) []single.Method {
	t := f.plans()
	var ms []single.Method
	if n == 0 {
		// Limit allocation while GC is paused. The already known layout
		// is used only by the explicitly labelled refit control.
		limit := min(128, max(1, (24<<20)/(128*len(f.data))))
		for _, name := range f.names(true) {
			ms = append(ms, single.Method{Name: name, Cap: limit, Run: func() { keepHidden = t.prepare(name) }})
		}
		if single.DoubleSequence != nil {
			ms = append(ms, single.Method{Name: "blas", Cap: limit, Run: func() { keep64 = doubles(f.data) }})
		}
		return ms
	}
	q := f.query(n)
	for _, name := range f.names(false) {
		p, _ := t.program(name)
		ms = append(ms, q.method(name, p))
	}
	if single.DoubleSequence != nil {
		ms = append(ms, q.blas(f.fixture))
	}
	return ms
}

func hiddenCounts(cases []spec) {
	out := csv.NewWriter(os.Stdout)
	record := func(values ...any) {
		var row []string
		for _, v := range values {
			row = append(row, fmt.Sprint(v))
		}
		if err := out.Write(row); err != nil {
			panic(err)
		}
	}
	record("case", "group", "m", "k", "tile", "row_abs", "input_limit", "method", "multiplies", "adds", "retained_B", "work_B", "levels", "internal", "leaves", "transfers", "corrections", "shared", "saved")
	for _, item := range cases {
		f := item.hidden()
		t := f.plans()
		qs := []query{f.query(1), f.query(4)}
		for _, name := range f.names(false) {
			p, s := t.program(name)
			for _, q := range qs {
				q.method(name, p)
			}
			record(f.name(), f.group, f.m, f.m, f.b, f.height, f.limit, name, p.mulCount, p.addCount, p.bytes, 8*p.work(1), s.Levels, s.Internal, s.Leaves, s.Transfers, s.Corrections, s.SharedTransfers, s.SavedMultiplies)
		}
		for _, method := range f.names(true) {
			if method != "known" && method != "votes" {
				continue
			}
			p := t.prepare(method)
			if p.Stats() != t.p.Stats() {
				panic(fmt.Sprintf("setup mismatch %s %s %+v", f.name(), method, p.Stats()))
			}
			v, _ := (hiddenSet{f: f, p: p}).program("tree")
			for _, q := range qs {
				q.method(method, v)
			}
		}
		if single.DoubleSequence != nil {
			for _, q := range qs {
				q.blas(f.fixture)
			}
		}
		out.Flush()
		if err := out.Error(); err != nil {
			panic(err)
		}
	}
}

func runHidden(phase, health string, seed uint64, smoke bool) {
	cases := hiddenCases()
	if phase == "counts" {
		hiddenCounts(cases)
		return
	}
	widths := []int{1, 4}
	if phase == "setup" {
		widths = []int{0}
	} else if phase != "product" {
		panic(phase)
	}
	if health == "" {
		panic("missing hierarchy reference log")
	}
	var jobs []benchpair.Job
	for _, s := range cases {
		for _, n := range widths {
			jobs = append(jobs, benchpair.Job{Name: s.name(), Group: s.group, M: s.dim(), K: s.dim(), N: n, Methods: func() []single.Method { return s.hidden().methods(n) }})
		}
	}
	log, err := os.OpenFile(health, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		panic(err)
	}
	benchpair.RunMatched(os.Stdout, os.Stderr, log, jobs, seed, smoke, "tree")
	if err := log.Close(); err != nil {
		panic(err)
	}
}
