// Command resbench measures compressed products on one CPU thread.
package main

import (
	"flag"
	fm "fmatrix"
	"fmatrix/internal/single"
	"fmatrix/residual"
	"fmt"
	"gonum.org/v1/gonum/blas"
	"gonum.org/v1/gonum/blas/gonum"
	"os"
	"runtime"
	"slices"
	"strings"
	"time"
)

type info struct {
	bytes, scratch, products, adds     int64
	left, right                        int
	abs, scaled                        float64
	lower                              int64
	certified                          bool
	retained                           int64
	route, grid                        string
	changes, corrections, fallbackCols int
}

type experiment struct {
	problem
	ref     reference
	methods []single.Method
	stats   map[string]info
	names   []string
}

func (e *experiment) want(names ...string) bool {
	for _, name := range names {
		if slices.Contains(e.names, name) {
			return true
		}
	}
	return false
}

func (e *experiment) add(name string, run func(), s info, cap int) {
	if !e.want(name) {
		return
	}
	if name != "prepare" && name != "search" && name != "scan" && name != "sort" && name != "left-scan" && name != "setup" {
		s.abs, s.scaled = e.check(e.ref, name, run)
	}
	if s.route == "" {
		s.route = name
	}
	if s.retained == 0 {
		s.retained = s.bytes
	}
	e.stats[name] = s
	e.methods = append(e.methods, single.Method{Name: name, Run: run, Cap: cap})
}

func planInfo(p *residual.Plan) info {
	s := p.Stats()
	return info{retained: p.RetainedBytes(), grid: fmt.Sprint(p.ProductGrid().Exact()), bytes: s.LeftBytes + s.RightBytes, scratch: s.ScratchBytes, products: s.Products, adds: s.RestoreAdds, left: s.LeftNNZ, right: s.RightNNZ}
}

func (e *experiment) verify(p *residual.Plan) {
	x, y := make([]float32, len(e.a)), make([]float32, len(e.b))
	p.Unpack(x, y)
	if !slices.Equal(x, e.a) || !slices.Equal(y, e.b) {
		panic("input recovery failed")
	}
}

func (e *experiment) setup(radius, span int) {
	a, b, c, m, k, n := e.a, e.b, e.c, e.m, e.k, e.n
	dense := info{bytes: 4 * int64(len(a)+len(b)), products: int64(m) * int64(k) * int64(n)}
	e.tryPaths(dense)
	e.exactPaths(dense)
	e.leftOnly()
	e.events()
	e.mixedProducts()
	e.stateProducts()
	e.twoStates()
	e.directCenter()
	e.compareSets()
	e.ordered()
	e.add("go", func() { fm.Mul(c, a, b, m, k, n) }, dense, 0)
	e.add("blocked", func() { fm.Blocked(c, a, b, m, k, n) }, dense, 0)
	e.add("gonum", func() { gonum.Implementation{}.Sgemm(blas.NoTrans, blas.NoTrans, m, n, k, 1, a, k, b, n, 0, c, n) }, dense, 0)
	if single.SGEMM != nil {
		e.addBLAS("blas", dense, false)
		// Matched control for a caller that must enter BLAS once per
		// product, including on rejection by TryExact.
		e.add("blas-call", func() { single.SGEMM(c, a, b, m, k, n, k) }, dense, 0)
		if n == 1 {
			e.addBLAS("gemv", dense, true)
		}
	}
	if e.want("patch") {
		d := fm.Patch(a, m, k, 128)
		var work fm.DictionaryWorkspace
		e.add("patch", func() { work.Mul(c, d, b, n) }, info{bytes: int64(d.Bytes() + 4*len(b)), products: -1}, 0)
	}
	if e.want("signs") {
		if d, ok := fm.PackSigns(a, b, m, k, n); ok {
			e.add("signs", func() { d.Mul(c) }, info{bytes: int64(d.Bytes()), products: -1}, 0)
		}
	}
	if e.want("pair8") {
		if d, ok := fm.PackMatchedBytes(a, b, m, k, n, true); ok {
			e.add("pair8", func() { d.Mul(c) }, info{bytes: int64(d.Bytes()), products: -1}, 0)
		}
	}
	if e.want("csr8") {
		if d, ok := fm.PackCSRBytes(a, b, m, k, n); ok {
			e.add("csr8", func() { d.Mul(c) }, info{bytes: int64(d.Bytes()), products: -1}, 0)
		}
	}
	path := func(opt residual.Options) *residual.Plan {
		p, err := residual.Prepare(a, b, m, k, n, opt)
		if err != nil {
			panic(err)
		}
		return p
	}
	if e.want("csr", "spmm") {
		roots := path(residual.Options{RowSpan: 1, ColSpan: 1})
		e.verify(roots)
		e.add("csr", func() { roots.Mul(c) }, planInfo(roots), 0)
		e.add("spmm", func() { roots.MulLeft(c, b) }, leftInfo(roots), 0)
	}
	if e.want("chain", "runs", "left", "prepare", "first", "merge") {
		opt := residual.Options{RowSpan: span, ColSpan: span}
		p := path(opt)
		e.verify(p)
		mark := make([]uint64, p.ScratchWords())
		s := planInfo(p)
		e.add("runs", func() { p.MulRuns(c, mark) }, s, 0)
		limit := max(1, int((32<<20)/max(1, s.bytes)))
		e.add("prepare", func() { runtime.KeepAlive(path(opt)) }, s, limit)
		e.add("first", func() { q := path(opt); q.MulRuns(c, make([]uint64, q.ScratchWords())) }, s, limit)
		s.scratch = 0
		e.add("chain", func() { p.Mul(c) }, s, 0)
		s.scratch = int64(p.MergeWords()) * 8
		e.add("merge", func() { p.MulMerged(c, mark[:p.MergeWords()]) }, s, 0)
		e.add("left", func() { p.MulLeft(c, b) }, leftInfo(p), 0)
	}
	if e.want("tree", "search", "tree-left", "tree-sweep") {
		build := func() (*residual.Plan, residual.Certificate) {
			g := residual.Graph{Radius: radius, Span: span}
			p, cert, err := residual.Optimize(a, b, m, k, n, residual.Search{Rows: g, Cols: g, Sweeps: 3})
			if err != nil {
				panic(err)
			}
			return p, cert
		}
		q, cert := build()
		e.verify(q)
		mark := make([]uint64, q.ScratchWords())
		s := planInfo(q)
		s.lower, s.certified = cert.LowerBound, cert.Optimal
		e.add("tree", func() { q.MulRuns(c, mark) }, s, 0)
		e.sweep("tree-sweep", q, s)
		e.add("tree-left", func() { q.MulLeft(c, b) }, leftInfo(q), 0)
		e.add("search", func() { p, _ := build(); runtime.KeepAlive(p) }, s, 1)
	}
}

func leftInfo(p *residual.Plan) info {
	s := p.Stats()
	return info{bytes: s.LeftBytes + 4*int64(s.K)*int64(s.N), products: int64(s.LeftNNZ) * int64(s.N), adds: int64(s.RowLinks) * int64(s.N), left: s.LeftNNZ, right: s.K * s.N}
}

func main() {
	cases := flag.String("cases", "step:256,cross:513x509x507,random:256", "comma separated kind:q or kind:mxkxn")
	names := flag.String("methods", "go,gonum,patch,csr,select,select-first", "comma separated methods; use blas only with -tags accelerate")
	seed := flag.Uint64("seed", 17, "data seed")
	order := flag.Uint64("order", 112, "timing order seed")
	radius := flag.Int("radius", 4, "tree candidate radius; zero means full")
	span := flag.Int("span", 0, "path and forest stripe width; zero means full")
	pairs := flag.Int("pairs", 6, "number of randomized orders, each followed by its reverse")
	target := flag.Duration("target", 10*time.Millisecond, "target batch length")
	probe := flag.Duration("probe", time.Millisecond, "target time for each independent reference probe")
	rights := flag.Int("rights", 0, "positive number of rotating dense right operands per cycle, for one-sided methods")
	flag.Parse()
	defer single.Start()()
	if *rights != 0 {
		streamTrials(os.Stdout, *cases, *names, *seed, *rights, single.Schedule{Pairs: *pairs, Target: *target, Seed: *order, Probe: *probe})
		return
	}
	out := single.NewOutput(os.Stdout, "case", "seed", "order_seed", "span", "radius", "input_bytes", "scratch_bytes", "products", "restore_adds", "left_nnz", "right_nnz", "max_abs", "max_scaled", "lower_bound", "certified", "retained_bytes", "route", "fp_exact", "state_changes", "corrections", "fallback_columns")
	for i, spec := range strings.Split(*cases, ",") {
		p := generate(spec, *seed)
		e := experiment{problem: p, ref: p.reference(), stats: make(map[string]info), names: strings.Split(*names, ",")}
		e.setup(*radius, *span)
		for _, name := range e.names {
			if _, ok := e.stats[name]; !ok {
				panic("method unavailable: " + name + " on " + spec)
			}
		}
		fmt.Fprintln(os.Stderr, spec, len(e.methods), "methods")
		sched := single.Schedule{Pairs: *pairs, Target: *target, Seed: *order + uint64(i), Probe: *probe}
		totals := map[string]float64{}
		sched.Run(e.methods, func(v single.Sample) {
			s := e.stats[v.Method]
			out.Add(v, spec, *seed, sched.Seed, *span, *radius, s.bytes, s.scratch, s.products, s.adds, s.left, s.right, s.abs, s.scaled, s.lower, s.certified, s.retained, s.route, s.grid, s.changes, s.corrections, s.fallbackCols)
			totals[v.Method] += float64(v.Wall) / float64(v.Reps)
		})
		out.Flush()
		for _, n := range e.names {
			fmt.Fprintf(os.Stderr, " %s=%.3f", n, totals[n]/(2*float64(*pairs))/1e6)
		}
		fmt.Fprintln(os.Stderr, "ms (diagnostic means)")
		runtime.GC()
	}
}
