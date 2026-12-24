// Command cornerbench compares exact products using the same single
// thread, balanced order and timing probes for each method.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
	"time"

	"fmatrix/corner"
	"fmatrix/internal/intproduct"
	"fmatrix/internal/single"
)

type info struct {
	in, retained, scratch int64
	c                     corner.Counts
	phase                 string
	byColumn              bool
}

type trial struct {
	*problem
	a0, b0    *corner.Matrix
	dst, want []int64
	methods   []single.Method
	meta      map[string]info
}

// Compare every element before timing. For large shapes the oracle
// computes (A L_k) F L_n^T independently of the two-sided scan.
// The measured FP64 BLAS must match it exactly.
func prepare(p *problem, names []string) *trial {
	a, b := must(corner.Pack(p.a, p.m, p.k)), must(corner.Pack(p.b, p.k, p.n))
	if a.Bound() != 0 && b.Bound() > (1<<53)/a.Bound()/int64(p.k) {
		panic("not certified for exact FP64 comparison")
	}
	t := &trial{problem: p, a0: a, b0: b, dst: make([]int64, p.m*p.n), want: make([]int64, p.m*p.n), meta: make(map[string]info)}
	if p.gaps != nil {
		p.gaps.Cross(t.want)
	} else if int64(p.m)*int64(p.n) <= 50_000_000/int64(p.k) {
		intproduct.Triple(t.want, p.a, p.b, p.m, p.k, p.n)
	} else {
		intproduct.OneRight(t.want, p.a, b.Entries(nil), make([]int64, p.k), p.k, p.n)
	}
	for _, name := range names {
		if _, exists := t.meta[name]; exists {
			panic("duplicate method")
		}
		t.configure(name)
	}
	return t
}

func (t *trial) check(name string) {
	for i, v := range t.want {
		if t.dst[i] != v {
			panic(fmt.Sprintf("%s: %s wrong at %d got %d want %d", t.spec, name, i, t.dst[i], v))
		}
	}
}

func (t *trial) configure(name string) {
	m, k, n := t.m, t.k, t.n
	v := info{phase: "multiply"}
	s := single.Method{Name: name}
	full := int64(4) * (int64(len(t.a)) + int64(len(t.b)))
	v.in = full
	c := t.dst
	for i := range c {
		c[i] = math.MinInt64
	}
	switch name {
	case "span", "span-rows", "span-cols", "span-first":
		build := corner.PrepareSpans
		if name == "span-rows" {
			build = corner.PrepareRowSpans
		}
		if name == "span-cols" {
			build = corner.PrepareColSpans
		}
		p := must(build(t.a0, t.b0))
		v.in, v.retained, v.c = p.Bytes(), p.Bytes(), p.Counts()
		v.scratch = int64(8) * int64(p.WorkLen())
		v.byColumn = p.ByColumn()
		work := make([]int64, p.WorkLen())
		if name == "span-first" {
			v.in = full
			s.Cap = 1
			v.phase = "dense-first"
			s.Run = func() {
				a, b := must(corner.Pack(t.a, m, k)), must(corner.Pack(t.b, k, n))
				q := must(build(a, b))
				if err := q.Mul(c, work); err != nil {
					panic(err)
				}
			}
		} else {
			s.Run = func() {
				if err := p.Mul(c, work); err != nil {
					panic(err)
				}
			}
		}
	case "degree", "rows", "cols", "first", "entries", "plan":
		plan := corner.Prepare
		if name == "rows" {
			plan = corner.PrepareRows
		}
		if name == "cols" {
			plan = corner.PrepareCols
		}
		p := must(plan(t.a0, t.b0))
		v.retained = p.Bytes()
		v.c = p.Counts()
		v.in = v.retained
		switch name {
		case "first":
			s.Cap = 1
			v.in = full
			v.phase = "dense-first"
			s.Run = func() {
				a, b := must(corner.Pack(t.a, m, k)), must(corner.Pack(t.b, k, n))
				q := must(corner.Prepare(a, b))
				if err := q.Mul(c); err != nil {
					panic(err)
				}
			}
		case "entries":
			s.Cap = 1
			e := t.a0.Entries(make([]corner.Entry, 0, t.a0.Count()))
			f := t.b0.Entries(make([]corner.Entry, 0, t.b0.Count()))
			v.in = 16 * (int64(len(e)) + int64(len(f)))
			q := must(corner.Prepare(must(corner.New(m, k, e)), must(corner.New(k, n, f))))
			v.retained = q.Bytes()
			v.phase = "entries-first"
			s.Run = func() {
				a, b := must(corner.New(m, k, e)), must(corner.New(k, n, f))
				q := must(corner.Prepare(a, b))
				if err := q.Mul(c); err != nil {
					panic(err)
				}
			}
		case "plan":
			s.Cap = 1
			v.in = t.a0.Bytes() + t.b0.Bytes()
			v.phase = "packed-first"
			s.Run = func() {
				q := must(corner.Prepare(t.a0, t.b0))
				if err := q.Mul(c); err != nil {
					panic(err)
				}
			}
		default:
			s.Run = func() {
				if err := p.Mul(c); err != nil {
					panic(err)
				}
			}
		}
	case "one-right":
		f := t.b0.Entries(make([]corner.Entry, 0, t.b0.Count()))
		z := make([]int64, k)
		v.in = 4*int64(len(t.a)) + 16*int64(cap(f))
		v.scratch = 8 * int64(k)
		s.Run = func() { intproduct.OneRight(c, t.a, f, z, k, n) }
	case "one-left":
		e := t.a0.Entries(make([]corner.Entry, 0, t.a0.Count()))
		z, bt := make([]int64, k+m), make([]int32, len(t.b))
		for j := range n {
			for u := range k {
				bt[j*k+u] = t.b[u*n+j]
			}
		}
		v.in = 4*int64(len(bt)) + 16*int64(cap(e))
		v.scratch = 8 * int64(len(z))
		s.Run = func() { intproduct.OneLeft(c, e, bt, z, m, k, n) }
	case "triple":
		s.Run = func() { intproduct.Triple(c, t.a, t.b, m, k, n) }
	case "gaps":
		if t.gaps == nil {
			panic("gaps requires time records")
		}
		v.in = 4 * (int64(m) + int64(n))
		s.Run = func() { t.gaps.Cross(c) }
	case "blas", "blas-at", "blas-64":
		if dgemm == nil {
			panic("use -tags accelerate with macOS BLAS")
		}
		var a []float64
		step := 0
		if name == "blas" {
			a = as64(t.a)
		} else {
			if name == "blas-64" {
				step = 64
			} else {
				step = m
			}
			a = panels(t.a, m, k, step)
		}
		v.in = 2 * full
		out := make([]float64, m*n)
		for i := range out {
			out[i] = math.NaN()
		}
		s.Batch = dgemm(out, a, as64(t.b), m, k, n, step)
		s.Run = func() { s.Batch(1) }
		s.Batch(1)
		for i, x := range out {
			if x != float64(t.want[i]) {
				panic(fmt.Sprintf("%s: %s mismatch at %d got %v want %d", t.spec, name, i, x, t.want[i]))
			}
		}
	default:
		panic("unknown method " + name)
	}
	if s.Batch == nil {
		s.Run()
		t.check(name)
	}
	if v.retained == 0 && v.phase == "multiply" {
		v.retained = v.in
	}
	t.methods = append(t.methods, s)
	t.meta[name] = v
}

func main() {
	cases := flag.String("cases", "odd:256x256x256,skew:256x256x256", "comma-separated family:mxkxn cases")
	rights := flag.Int("rights", 1, "one matrix pair per case")
	methods := flag.String("methods", "degree,rows,cols,one-right,one-left,first", "comma-separated methods")
	pairs := flag.Int("pairs", 6, "forward/reverse pairs")
	seed := flag.Uint64("seed", 20270124, "data seed")
	order := flag.Uint64("order", 20285124, "permutation seed")
	target := flag.Duration("target", 20*time.Millisecond, "target measurement time")
	probe := flag.Duration("probe", 10*time.Millisecond, "bracketing reference time")
	flag.Parse()
	if *rights != 1 {
		panic("cornerbench times one pair of matrices")
	}
	defer single.Start()()
	out := single.NewOutput(os.Stdout, "case", "seed", "order_seed", "m", "k", "n", "input_bytes", "retained_bytes", "scratch_bytes", "result_bytes", "dense32_bytes", "left_count", "right_count", "left_bound", "right_bound", "row_terms", "col_terms", "visits", "sources", "phase", "by_column", "exact")
	for pos, spec := range strings.Split(*cases, ",") {
		t := prepare(load(spec, *seed), strings.Split(*methods, ","))
		sch := single.Schedule{Pairs: *pairs, Target: *target, Probe: *probe, Seed: *order + uint64(pos)}
		fmt.Fprintln(os.Stderr, spec, len(t.methods), "verified")
		sch.Run(t.methods, func(obs single.Sample) {
			v := t.meta[obs.Method]
			out.Add(obs, spec, *seed, sch.Seed, t.m, t.k, t.n, v.in, v.retained, v.scratch,
				int64(len(t.want))*8, 4*(int64(len(t.a))+int64(len(t.b))), t.a0.Count(), t.b0.Count(),
				t.a0.Bound(), t.b0.Bound(), v.c.Rows, v.c.Cols, v.c.Visits, v.c.Sources, v.phase, v.byColumn, true)
		})
		out.Flush()
		runtime.KeepAlive(t)
	}
}
