package main

import (
	"encoding/csv"
	"fmatrix/blockstar"
	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
	"fmatrix/internal/sumcases"
	"fmatrix/mixedrank"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"slices"
)

func rankCases() []spec {
	var out []spec
	for _, b := range []int{7, 9, 11, 15, 23, 31} {
		out = append(out, spec{"two", b, 0})
	}
	for _, b := range []int{15, 31} {
		out = append(out, spec{"vary", b, 0}, spec{"permuted", b, 0})
	}
	return append(out, spec{"trap", 15, 0}, spec{"noise", 31, 0})
}

func (s spec) rankPerm() ([]int, []int) {
	rng := rand.New(rand.NewPCG(113, uint64(s.dim())))
	return rng.Perm(s.dim()), rng.Perm(s.dim())
}

func (s spec) rankFixture() fixture {
	b, m := s.b, s.dim()
	var a []int64
	switch s.group {
	case "two":
		a = sumcases.MixedRankTwo(b)
	case "vary":
		a, _ = sumcases.IrregularTwo(b, uint64(100*b))
	case "permuted":
		orig := sumcases.MixedRankTwo(b)
		rows, cols := s.rankPerm()
		a = make([]int64, len(orig))
		for i, u := range rows {
			for j, v := range cols {
				a[i*m+j] = orig[u*m+v]
			}
		}
	case "trap":
		a = sumcases.ProbeTrap(b)
	case "noise":
		a = s.make().data
	default:
		panic("rank case")
	}
	var height int64
	for i := range m {
		var sum int64
		for _, v := range a[i*m:][:m] {
			if v <= 0 || v > math.MaxInt64/15-sum {
				panic("int64 row bound")
			}
			sum += v
		}
		height = max(height, sum)
	}
	return fixture{s, m, a, height <= int64(1<<53)/15}
}

// All row and column controls use the same integer factors as cut.
// Fixed-orientation controls need neither a pairing nor a certificate.
type rankStats struct {
	field mixedrank.Stats
	lower int
	mask  []bool
}

var rankLabels = []string{"dense", "bsr", "blocks", "rows", "cols", "rows-nz", "cols-nz", "greedy", "probe", "cut", "cut-nz"}

func rankPlan(f fixture, name string) (plan, rankStats) {
	d := mixedrank.Shape{Rows: f.m, Cols: f.m, Height: f.b, Width: f.b}
	var info rankStats
	switch name {
	case "dense":
		return dense(f), info
	case "bsr":
		return bsr(f), info
	case "blocks":
		return stars(extract(f), blockstar.Mixed), info
	}

	var m *mixedrank.Integer
	var s mixedrank.Split
	var err error
	switch name {
	case "cut", "cut-nz":
		s, info.lower, err = mixedrank.ComponentCut(mixedrank.Project(f.data), d)
	case "rows", "cols", "rows-nz", "cols-nz":
		s.ByRow = make([]bool, (f.m/f.b)*(f.m/f.b))
		if name == "rows" || name == "rows-nz" {
			for i := range s.ByRow {
				s.ByRow[i] = true
			}
		}
	case "probe", "greedy":
		mode := mixedrank.Probe
		if name == "greedy" {
			mode = mixedrank.Greedy
		}
		m, info.field, s, err = mixedrank.CompileInteger(f.data, d, mixedrank.Options{Mode: mode})
	default:
		panic(name)
	}
	if err != nil {
		panic(err)
	}
	if m == nil {
		m, info.field, err = mixedrank.CompileLifted(f.data, d, s)
		if err != nil {
			panic(err)
		}
	}
	info.mask = s.ByRow

	if name == "cut-nz" || name == "rows-nz" || name == "cols-nz" {
		q := m.Sparse()
		return plan{mul: func(y, x, w []int64, n int) {
			if err := q.Mul(y, x, n, w); err != nil {
				panic(err)
			}
		},
			words: q.WorkLen(), fixedWork: true, mulCount: q.Multiplies(), addCount: q.Additions(), bytes: q.RetainedBytes()}, info
	}
	return plan{mul: func(y, x, w []int64, n int) {
		if err := m.Mul(y, x, n, w); err != nil {
			panic(err)
		}
	},
		words: m.WorkLen(), fixedWork: true, mulCount: info.field.Multiplies, addCount: info.field.Additions, bytes: m.RetainedBytes()}, info
}

func rankCounts(cases []spec) {
	out := csv.NewWriter(os.Stdout)
	record := func(values ...any) {
		var fields []string
		for _, v := range values {
			fields = append(fields, fmt.Sprint(v))
		}
		if err := out.Write(fields); err != nil {
			panic(err)
		}
	}
	record("case", "group", "m", "k", "tile", "method", "multiplies", "adds", "retained_B", "work_B1", "work_B4", "fp64", "rank", "witness", "pair_bound", "cut_bound", "fallbacks", "nonzero", "row_blocks", "same_mask", "types")
	for _, s := range cases {
		f := s.rankFixture()
		_, anchor := rankPlan(f, "cut")
		qs := []query{queries(f, 1), queries(f, 4)}
		for _, name := range rankLabels {
			p, info := rankPlan(f, name)
			for _, q := range qs {
				q.method(name, p)
			}
			row := 0
			for _, v := range info.mask {
				if v {
					row++
				}
			}
			z := info.field
			record(f.name(), f.group, f.m, f.m, f.b, name, p.mulCount, p.addCount, p.bytes, p.work(1)*8, p.work(4)*8, f.exact64, z.Rank, z.RankLower, z.Lower, info.lower, z.Fallbacks, z.Nonzero, row, slices.Equal(info.mask, anchor.mask), p.stats.Kinds)
		}

		if f.exact64 && single.DoubleSequence != nil {
			for _, q := range qs {
				q.blas(f)
			}
		}
		out.Flush()
		if err := out.Error(); err != nil {
			panic(err)
		}
	}
}

func rankMethods(f fixture, n int) []single.Method {
	var ms []single.Method
	if n != 0 {
		q := queries(f, n)
		for _, name := range rankLabels {
			p, _ := rankPlan(f, name)
			ms = append(ms, q.method(name, p))
		}
		if f.exact64 && single.DoubleSequence != nil {
			ms = append(ms, q.blas(f))
		}
	} else {
		// Preparation can allocate much more than the retained program.
		// Cap repeated transformations while the timing harness pauses GC.
		cap := min(64, max(1, (24<<20)/(256*len(f.data))))
		for _, name := range rankLabels {
			if name == "dense" {
				continue
			}
			ms = append(ms, single.Method{Name: name, Cap: cap, Run: func() { keep, _ = rankPlan(f, name) }})
		}
		if f.exact64 && single.DoubleSequence != nil {
			ms = append(ms, single.Method{Name: "blas", Cap: cap, Run: func() { keep64 = doubles(f.data) }})
		}
	}
	return ms
}

func runRank(phase, health string, seed uint64, smoke bool) {
	data := rankCases()
	if phase == "counts" {
		rankCounts(data)
		return
	}
	var jobs []benchpair.Job
	widths := []int{1, 4}
	if phase == "setup" {
		widths = []int{0}
	} else if phase != "product" {
		panic(phase)
	}
	if health == "" {
		panic("rank timing needs -health path")
	}
	for _, s := range data {
		for _, n := range widths {
			jobs = append(jobs, benchpair.Job{Name: s.name(), Group: s.group, M: s.dim(), K: s.dim(), N: n, Methods: func() []single.Method { return rankMethods(s.rankFixture(), n) }})
		}
	}
	f, err := os.OpenFile(health, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		panic(err)
	}
	benchpair.RunMatched(os.Stdout, os.Stderr, f, jobs, seed, smoke, "cut")
	if err := f.Close(); err != nil {
		panic(err)
	}
}
