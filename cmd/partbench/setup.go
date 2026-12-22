package main

import (
	"bytes"
	"flag"
	"fmatrix/blockquant"
	"fmatrix/internal/single"
	"fmatrix/lowbit"
	"fmt"
	"math"
	"os"
	"runtime"
	"strings"
)

var useChord = flag.Bool("chord", false, "use the bounded scale search in the product and preparation experiments")
var prep = flag.String("prepare", "", "measure a comma-separated list of preparation methods instead of products")
var apply = flag.Bool("apply", false, "also interleave multiplication timing with the specified preparations")

type operator interface {
	Bytes() int64
	MulVec([]float32, []int8) error
}

type factory struct {
	plan  *candidate
	input int64
	build func() operator
	alloc uint64
}

// Factory builders must start from the source samples or the in-memory
// binary record, never from a pre-fitted scale or an old search table.
var conventional func(*problem, *blockquant.Plan, int) operator

// The benchmark build preserves the pre-switch kernel for the
// unsuffixed controls, including readback and end-to-end preparation.
var original = func(p *lowbit.SegmentedLeft) operator { return p }

func (p *problem) factory(name string, plans map[string]*candidate) factory {
	if base, ok := strings.CutPrefix(name, "read-"); ok {
		v := plans[base]
		if v == nil {
			panic("unknown stored operator " + base)
		}
		var data bytes.Buffer
		n := must(must(v.plan.Pack()).WriteTo(&data))
		return factory{plan: v, input: n, build: func() operator {
			return original(must(lowbit.ReadSegments(bytes.NewReader(data.Bytes()), n-20)))
		}}
	}
	g := 512
	if strings.HasSuffix(name, "32") {
		g = 32
	}
	target := p.m / 8 * ((p.k + g - 1) / g)
	fit := blockquant.MaxAbs
	if strings.HasPrefix(name, "best") || strings.HasPrefix(name, "tight") {
		fit = p.solver
	}
	n := int64(4 * p.m * p.k)
	switch name {
	case "std32", "std512", "best32", "best512":
		if conventional == nil {
			panic("need benchcontrol")
		}
		id := map[string]string{"std32": "peak32", "std512": "peak512", "best32": "fit32", "best512": "fit512"}[name]
		return factory{plan: plans[id], input: n, build: func() operator {
			u := must(blockquant.Uniform(p.w, p.m, p.k, g, fit))
			return conventional(p, u, g)
		}}
	case "fit", "peak":
		if name == "fit" {
			fit = p.solver
		}
		return factory{plan: plans[name], input: n, build: func() operator {
			u := must(blockquant.Partition(p.w, p.m, p.k, 16, target, fit))
			return original(must(u.Pack()))
		}}
	case "match32", "match512", "tight32", "tight512":
		return factory{plan: plans[name], input: n, build: func() operator {
			bound := must(blockquant.Uniform(p.w, p.m, p.k, g, fit)).SquaredError
			c := must(blockquant.Analyze(p.w, p.m, p.k, 16, target, p.solver))
			return original(must(must(c.Within(bound)).Pack()))
		}}
	default:
		panic("unknown preparation " + name)
	}
}

func (p *problem) verify(f *factory) operator {
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	v := f.build()
	runtime.ReadMemStats(&after)
	f.alloc = after.TotalAlloc - before.TotalAlloc
	if v.Bytes() != int64(p.m*p.k/2+32*len(f.plan.plan.Segments)) {
		panic("prepared size")
	}
	dst := make([]float32, p.m)
	for q := range p.count {
		if err := v.MulVec(dst, p.vector(q)); err != nil {
			panic(err)
		}
		for i, u := range dst {
			if math.Float32bits(u) != math.Float32bits(f.plan.oracle[q*p.m+i]) {
				panic("prepared operator differs")
			}
		}
	}
	return v
}

func prepare(cases string, count int, seed uint64, sch single.Schedule) {
	out := single.NewOutput(os.Stdout, "case", "seed", "order_seed", "input_bytes", "scratch_bytes", "retained_bytes", "alloc_once", "segments", "relative_w", "max_abs", "max_scaled", "cycles", "rights", "phase")
	for j, spec := range strings.Split(cases, ",") {
		p := load(spec, seed, count)
		plans := p.candidates()
		labels := strings.Split(*prep, ",")
		info := make(map[string]factory)
		methods := make([]single.Method, 0, len(labels))
		var last operator
		dst := make([]float32, p.m)
		for _, name := range labels {
			f := p.factory(name, plans)
			op := p.verify(&f)
			info[name] = f
			methods = append(methods, single.Method{Name: name, Run: func() { last = f.build() }, Cap: 1})
			if *apply {
				methods = append(methods, single.Method{Name: "apply-" + name, Run: func() {
					for i := range count {
						if err := op.MulVec(dst, p.vector(i)); err != nil {
							panic(err)
						}
					}
				}})
			}
		}
		s := sch
		s.Seed += uint64(j)
		fmt.Fprintln(os.Stderr, p.name(), len(labels), "preparations verified")
		s.Run(methods, func(sample single.Sample) {
			name, hot := strings.CutPrefix(sample.Method, "apply-")
			f := info[name]
			groups := len(f.plan.plan.Segments)
			cycles := sample.Reps
			var n int64 = int64(p.m*p.k/2 + 32*groups)
			input, retained, alloc, phase := f.input, n, f.alloc, "build"
			if hot {
				phase = "apply"
				input = n + int64(p.k)
				retained = n + int64(count*p.k)
				alloc = 0
				sample.Reps *= count
			}
			out.Add(sample, p.name(), seed, s.Seed, input, "", retained, alloc, groups, f.plan.relW, 0, 0, cycles, count, phase)
		})
		runtime.KeepAlive(last)
		out.Flush()
	}
}
