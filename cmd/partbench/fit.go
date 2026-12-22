package main

import (
	"flag"
	"fmatrix/blockquant"
	"fmatrix/internal/single"
	"fmt"
	"math"
	"math/bits"
	"math/rand/v2"
	"os"
	"runtime"
	"strconv"
	"strings"
)

var fitQueries = flag.String("fit-query", "", "time scale search: comma-separated widths, row, tree32 or tree512")
var fitRows = flag.Int("fit-rows", 32, "leading rows to use in scale search experiments")

type fitSource struct {
	name string
	m, k int
	w    []float32
	norm float64
}

func newFitSource(spec string, seed uint64, rows int) *fitSource {
	var w []float32
	name, sz, _ := strings.Cut(spec, ":")
	k := must(strconv.Atoi(sz))
	if k < 1 || k > 1<<19 || rows < 1 || rows > 1024 {
		panic("invalid fit benchmark size")
	}
	switch name {
	case "normal", "uniform", "repeat":
		r := rand.New(rand.NewPCG(seed, 0x11109))
		w = make([]float32, rows*k)
		for j := range w {
			switch name {
			case "normal":
				w[j] = float32(r.NormFloat64())
			case "uniform":
				w[j] = 2*r.Float32() - 1
			case "repeat":
				w[j] = float32(r.IntN(19)-9) / 8
			}
		}
	default:
		p := load(spec, seed, 1)
		if p.m < rows {
			panic("not enough rows")
		}
		w = p.w[:rows*k]
	}
	var norm float64
	for _, z := range w {
		norm += float64(z) * float64(z)
	}
	return &fitSource{name, rows, k, w, norm}
}

func (f *fitSource) query(query string, fit blockquant.Fit) *blockquant.Plan {
	switch query {
	case "tree32", "tree512":
		width := must(strconv.Atoi(query[4:]))
		budget := ((f.m + 7) / 8) * ((f.k + width - 1) / width)
		return must(blockquant.Partition(f.w, f.m, f.k, 16, budget, fit))
	case "row":
		return must(blockquant.Uniform(f.w, f.m, f.k, max(16, 1<<bits.Len(uint(f.k-1))), fit))
	default:
		return must(blockquant.Uniform(f.w, f.m, f.k, must(strconv.Atoi(query)), fit))
	}
}

// Compare reconstructed values directly as well as total error.
// Equal fits may encode a constant or a zero row in different ways.
func (f *fitSource) reconstruct(p *blockquant.Plan) []float64 {
	x := make([]float64, len(f.w))
	row, col := 0, 0
	for _, s := range p.Segments {
		end := min(f.k, col+s.Width)
		for r := range min(8, f.m-row) {
			for j := col; j < end; j++ {
				i := (row+r)*f.k + j
				x[i] = float64(p.Digits[i]) * float64(s.Scale[r])
			}
		}
		col = end
		if col == f.k {
			col = 0
			row += 8
		}
	}
	if col != 0 || row != 8*((f.m+7)/8) {
		panic("wrong coverage")
	}
	var loss float64
	for i, v := range x {
		z := v - float64(f.w[i])
		loss += z * z
	}
	if math.Abs(loss-p.SquaredError) > 1e-12*f.norm {
		panic("inconsistent loss")
	}
	return x
}

type fitRun struct {
	output *single.Output
	order  single.Schedule
	seed   uint64
}

var separateSort func([]float32, int, int, int, int) (*blockquant.Plan, error)

type fitQuery struct {
	label string
	kind  blockquant.Fit
}

func (r *fitRun) run(f *fitSource, query string) {
	name := fmt.Sprintf("%s-%dx%d-%s", f.name, f.m, f.k, query)
	methods := []fitQuery{
		{"sweep", blockquant.LeastSquares}, {"chord", blockquant.Chord},
	}
	if separateSort != nil && strings.HasPrefix(query, "tree") {
		methods = append(methods, fitQuery{"separate", blockquant.Chord})
	}
	var last *blockquant.Plan
	var trials []single.Method
	info := make(map[string][]any)
	var ref []float64
	var baseline float64
	for _, m := range methods {
		run := func() { last = f.query(query, m.kind) }
		if m.label == "separate" {
			width := must(strconv.Atoi(query[4:]))
			budget := ((f.m + 7) / 8) * ((f.k + width - 1) / width)
			run = func() { last = must(separateSort(f.w, f.m, f.k, 16, budget)) }
		}
		runtime.GC()
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		run()
		runtime.ReadMemStats(&after)
		alloc := after.TotalAlloc - before.TotalAlloc
		actual := f.reconstruct(last)
		if ref == nil {
			ref = actual
			baseline = last.SquaredError
		}
		var deltamax float64
		diff := 0
		for i, v := range actual {
			if v != ref[i] {
				diff++
				deltamax = max(deltamax, math.Abs(v-ref[i]))
			}
		}
		delta := relative(math.Abs(last.SquaredError-baseline), f.norm)
		if !(delta <= 1e-6) {
			panic("solver error discrepancy")
		}
		info[m.label] = []any{name, r.seed, r.order.Seed, len(f.w) * 4, alloc, len(f.w),
			len(last.Segments), relative(last.SquaredError, f.norm), delta * delta, diff, deltamax}
		cap := int(min(128, (16<<20)/max(1, alloc)))
		trials = append(trials, single.Method{Name: m.label, Run: run, Cap: max(1, cap)})
	}
	fmt.Fprintln(os.Stderr, name, "verified")
	r.order.Run(trials, func(s single.Sample) {
		r.output.Add(s, info[s.Method]...)
	})
	runtime.KeepAlive(last)
	r.output.Flush()
	r.order.Seed++
}

func runFit(cases, queries string, rows int, seed uint64, sch single.Schedule) {
	out := single.NewOutput(os.Stdout, "case", "seed", "order_seed", "input_bytes", "alloc_once", "weights", "segments", "relative_w", "normalized_loss_diff", "reconstructed_diff", "max_abs")
	r := fitRun{out, sch, seed}
	for _, spec := range strings.Split(cases, ",") {
		source := newFitSource(spec, seed, rows)
		for _, query := range strings.Split(queries, ",") {
			r.run(source, query)
		}
	}
}
