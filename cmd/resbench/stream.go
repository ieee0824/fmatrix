package main

import (
	fm "fmatrix"
	"fmatrix/internal/single"
	"fmatrix/residual"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"runtime"
	"slices"
	"strings"
)

// A timed iteration covers a complete sequence of different inputs.
// Report the repetition count in individual products for those methods.
// Preparation, when requested, is always measured once per repetition.
type streamMethod struct {
	single.Method
	info
	peak residual.Grid
	mul  func([]float32)
}

func (p problem) stream(names []string, count int) ([]streamMethod, int) {
	m, k, n := p.m, p.k, p.n
	if count < 1 || count > 4096 || k*n > (1<<26)/count || m*k > 1<<26 || !p.integer {
		panic("use small integral matrices and up to 256 MiB of right operands")
	}
	// The left factor may come from a window or a square step. Their
	// original product shortcuts cannot verify a replacement operand.
	p.kind = "rhs-" + p.kind
	p.windows = nil
	p.bins = nil
	domain := residual.Grid{Exponent: 0, Units: 127}
	pool := make([]float32, k*n*count)
	rng := rand.New(rand.NewPCG(p.seed, 0x5771))
	for i := range pool {
		pool[i] = float32(rng.IntN(255) - 127)
	}
	if !domain.Covers(pool) {
		panic("invalid generated domain")
	}
	for q := 1; q < count; q++ {
		if slices.Equal(pool[(q-1)*k*n:q*k*n], pool[q*k*n:(q+1)*k*n]) {
			panic("identical consecutive operands")
		}
	}
	a, c := p.a, p.c
	baseBytes := int64(4 * k * n)
	dense := info{bytes: baseBytes + int64(4*m*k), products: int64(m) * int64(k) * int64(n)}
	makeLeft := func() residual.Left {
		// Allow dense negative controls, regardless of the default
		// rejection policy. Arithmetic is always checked independently.
		l, ok := residual.TryLeft(a, m, k, int64(m*k))
		if !ok {
			panic("inexact path in stream input")
		}
		return l
	}
	makeState := func(l residual.Left) *residual.Baseline {
		b, err := residual.FromPath(l)
		if err != nil {
			panic(err)
		}
		return b
	}
	var methods []streamMethod
	add := func(name string, f func([]float32), data info, peak residual.Grid, check bool) {
		if !slices.Contains(names, name) {
			return
		}
		data.route = name
		if data.retained == 0 {
			data.retained = data.bytes
		}
		if check {
			if !peak.ExactWith(domain) {
				panic("no proof for " + name)
			}
			data.grid = "true"
		}
		run := func() {
			for q := range count {
				f(pool[q*k*n : (q+1)*k*n])
			}
		}
		method := single.Method{Name: name, Run: run}
		if name == "blas" || name == "gemv" {
			method.Batch = single.BLASSequence(c, a, pool, m, k, n, k, name == "gemv", count)
		}
		methods = append(methods, streamMethod{method, data, peak, f})
	}
	checked := func(f func([]float32)) func([]float32) {
		return func(b []float32) {
			if !domain.Covers(b) {
				panic("out of domain")
			}
			f(b)
		}
	}
	prep := func(name string, run func(), s info, peak residual.Grid) {
		if !slices.Contains(names, name) {
			return
		}
		s.route = name
		s.bytes -= baseBytes
		s.retained -= baseBytes
		s.products = 0
		s.scratch = 0
		s.right = 0
		s.grid = "true"
		methods = append(methods, streamMethod{single.Method{Name: name, Run: run, Cap: batchCap(run)}, s, peak, nil})
	}
	// Rebuild the factor from the dense left input exactly once per
	// complete cycle. The timer covers certification, allocation and
	// all count products. A separate verification visits every right
	// operand, including those whose outputs the next call overwrites.
	total := func(name string, build func() func([]float32), s info, peak residual.Grid) {
		for _, scan := range []bool{false, true} {
			label := name + "-total"
			if scan {
				label += "-checked"
			}
			if !slices.Contains(names, label) {
				continue
			}
			factory := func() func([]float32) {
				f := build()
				if scan {
					return checked(f)
				}
				return f
			}
			run := func() {
				f := factory()
				for q := range count {
					f(pool[q*k*n : (q+1)*k*n])
				}
			}
			s.route, s.grid = label, "true"
			methods = append(methods, streamMethod{single.Method{Name: label, Run: run, Cap: batchCap(run)}, s, peak, factory()})
		}
	}
	if single.BLASSequence != nil {
		f := func(b []float32) { single.SGEMM(c, a, b, m, k, n, k) }
		add("blas", f, dense, residual.Grid{}, false)
		add("blas-call", f, dense, residual.Grid{}, false)
		if n == 1 {
			add("gemv", func(b []float32) { single.SGEMV(c, a, b, m, k, k) }, dense, residual.Grid{}, false)
		}
	}
	add("go", func(b []float32) { fm.Mul(c, a, b, m, k, n) }, dense, residual.Grid{}, false)
	use := func(l residual.Left, name string) (info, residual.Grid) {
		x := make([]float32, len(a))
		l.Unpack(x)
		if !slices.Equal(x, a) {
			panic("left round trip")
		}
		s := info{bytes: l.Bytes() + baseBytes, retained: l.RetainedBytes() + baseBytes,
			products: int64(l.Nonzeros()) * int64(n), adds: int64(l.Links()) * int64(n), left: l.Nonzeros(), right: k * n}
		g := l.PeakGrid()
		do := func(b []float32) { l.Mul(c, b, n) }
		add(name, do, s, g, true)
		add(name+"-checked", checked(do), s, g, true)
		if wide, ok := any(l).(interface {
			MulGeneric([]float32, []float32, int)
		}); ok {
			add(name+"-wide", func(x []float32) { wide.MulGeneric(c, x, n) }, s, g, true)
		}
		return s, g
	}
	if slices.Contains(names, "spmm") || slices.Contains(names, "spmm-checked") || slices.Contains(names, "spmm-wide") {
		d, err := residual.WeightedLeft(a, m, k, nil, math.MaxUint32)
		if err != nil {
			panic(err)
		}
		use(d, "spmm")
	}
	l := makeLeft()
	s, g := use(l, "one")
	total("one", func() func([]float32) {
		q := makeLeft()
		if !q.PeakGrid().ExactWith(domain) {
			panic("no path proof")
		}
		return func(x []float32) { q.Mul(c, x, n) }
	}, s, g)
	prep("prepare-one", func() {
		q := makeLeft()
		if !q.PeakGrid().ExactWith(domain) {
			panic("no path proof")
		}
		runtime.KeepAlive(q)
	}, s, g)
	if slices.ContainsFunc(names, func(s string) bool { return strings.HasPrefix(s, "state") || s == "prepare-state" }) {
		b := makeState(l)
		x := make([]float32, len(a))
		b.Unpack(x)
		if !slices.Equal(x, a) {
			panic("baseline round trip")
		}
		z := b.Changes() + b.Corrections()
		d := info{bytes: b.Bytes() + baseBytes, retained: b.Bytes() + baseBytes, scratch: int64(4 * n), products: int64(z) * int64(n), left: z, right: k * n,
			changes: b.Changes(), corrections: b.Corrections(), fallbackCols: b.FallbackColumns()}
		work := make([]float32, n)
		u := b.PeakGrid()
		do := func(x []float32) { b.Mul(c, x, work, n) }
		total("state", func() func([]float32) {
			q := makeState(makeLeft())
			if !q.PeakGrid().ExactWith(domain) {
				panic("no state proof")
			}
			w := make([]float32, n)
			return func(x []float32) { q.Mul(c, x, w, n) }
		}, d, u)
		add("state", do, d, u, true)
		add("state-checked", checked(do), d, u, true)
		if wide, ok := any(b).(interface {
			MulGeneric([]float32, []float32, []float32, int)
		}); ok {
			add("state-wide", func(x []float32) { wide.MulGeneric(c, x, work, n) }, d, u, true)
		}
		prep("prepare-state", func() {
			q := makeState(makeLeft())
			if !q.PeakGrid().ExactWith(domain) {
				panic("no state proof")
			}
			runtime.KeepAlive(q)
		}, d, u)
	}
	if len(methods) == 0 || len(names) != len(methods) {
		panic("unavailable or duplicate stream methods, check -tags accelerate, -methods and n")
	}
	for q := range count {
		p.b = pool[q*k*n : (q+1)*k*n]
		r := p.reference()
		for _, f := range methods {
			if f.mul == nil {
				continue
			}
			p.check(r, f.Name, func() { f.mul(p.b) })
			if q+1 == count {
				p.check(r, f.Name, f.Run)
				if f.Batch != nil {
					p.check(r, f.Name, func() { f.Batch(2) })
				}
			}
		}
	}
	return methods, len(pool) * 4
}

func streamTrials(w io.Writer, cases, names string, seed uint64, count int, sch single.Schedule) {
	out := single.NewOutput(w, "case", "seed", "order_seed", "input_bytes", "scratch_bytes", "products", "restore_adds", "left_nnz", "right_nnz", "max_abs", "max_scaled", "retained_bytes", "route", "fp_exact", "state_changes", "corrections", "fallback_columns", "rights", "pool_bytes", "peak_exp", "peak_units", "cycles")
	for i, spec := range strings.Split(cases, ",") {
		p := generate(spec, seed)
		ms, pool := p.stream(strings.Split(names, ","), count)
		cycle := make([]single.Method, len(ms))
		stats := make(map[string]streamMethod)
		for j, f := range ms {
			cycle[j] = f.Method
			stats[f.Name] = f
		}
		s := sch
		s.Seed += uint64(i)
		label := fmt.Sprintf("%s@%d", spec, count)
		fmt.Fprintln(os.Stderr, label, "verified", len(ms), "methods")
		s.Run(cycle, func(v single.Sample) {
			d := stats[v.Method]
			cycles := v.Reps
			if d.mul != nil {
				v.Reps *= count
			}
			out.Add(v, label, seed, s.Seed, d.bytes, d.scratch, d.products, d.adds, d.left, d.right, d.abs, d.scaled, d.retained, d.route, d.grid, d.changes, d.corrections, d.fallbackCols, count, pool, d.peak.Exponent, d.peak.Units, cycles)
		})
		out.Flush()
		runtime.GC()
	}
}
