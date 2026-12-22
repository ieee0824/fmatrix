package main

import (
	"flag"
	"fmatrix/internal/single"
	"fmatrix/lowbit"
	"fmt"
	"math"
	"math/bits"
	"os"
	"runtime"
	"strings"
	"time"
)

type metadata struct {
	v                 *candidate
	bytes             int64
	maxAbs, maxScaled float64
}

type trial struct {
	*problem
	values  map[string]*candidate
	dst     []float32
	methods []single.Method
	info    map[string]metadata
}

func (p *trial) add(name string, v *candidate, bytes int64, run func([]float32, []int8) error) {
	for i := range p.count {
		for j := range p.dst {
			p.dst[j] = float32(math.NaN())
		}
		if err := run(p.dst, p.vector(i)); err != nil {
			panic(err)
		}
		for j, u := range p.dst {
			if math.Float32bits(u) != math.Float32bits(v.oracle[i*p.m+j]) {
				panic(fmt.Sprintf("wrong %s input %d row %d", name, i, j))
			}
		}
	}
	p.methods = append(p.methods, single.Method{Name: name, Run: func() {
		for i := range p.count {
			if err := run(p.dst, p.vector(i)); err != nil {
				panic(err)
			}
		}
	}})
	p.info[name] = metadata{v: v, bytes: bytes}
}

var controls func(*trial, string) bool

func (p *problem) setup(names []string) *trial {
	t := &trial{problem: p, values: p.candidates(), dst: make([]float32, p.m), info: make(map[string]metadata)}
	for _, name := range names {
		if _, ok := t.info[name]; ok {
			panic("duplicate method")
		}
		if controls != nil && controls(t, name) {
			continue
		}
		switch name {
		case "blas":
			t.blas()
		case "fixed32", "fixed512":
			g := 512
			if name == "fixed32" {
				g = 32
			}
			v := t.values["peak"+name[5:]]
			s := p.uniform(v, g)
			t.add(name, v, s.Bytes(), func(dst []float32, x []int8) error { return s.MulVec(dst, x, nil, nil) })
		default:
			v := t.values[name]
			if v == nil {
				panic("unknown method " + name)
			}
			s := original(must(v.plan.Pack()))
			t.add(name, v, s.Bytes(), s.MulVec)
		}
	}
	return t
}

func (p *problem) quality(v *candidate) []any {
	var widths [16]int
	if v == nil {
		zeros := 0
		for _, x := range p.w {
			if x == 0 {
				zeros++
			}
		}
		return []any{"blas", 0, 0, 0, 0, fmt.Sprint(widths[:]), 0, 0, 0, float64(zeros) / float64(len(p.w))}
	}
	start := 0
	var shortest, longest int
	shortest = p.k
	for _, z := range v.plan.Segments {
		n := min(p.k-start, z.Width)
		shortest = min(shortest, n)
		longest = max(longest, n)
		widths[bits.TrailingZeros(uint(z.Width))-4]++
		start = (start + n) % p.k
	}
	return []any{v.name, v.target, len(v.plan.Segments), shortest, longest, fmt.Sprint(widths[:]), v.relW, v.relY, v.relRMS, float64(v.zeros) / float64(p.m*p.k)}
}

func main() {
	cases := flag.String("cases", "q11:1280,down23:4480,mnist:784", "source:columns list")
	methods := flag.String("methods", "fixed32,fixed512,peak512,peak,fit,half,double", "peak32,fit32,fit512,match32,match512,tight32,tight512 also available, or explicit/std32/std512/best32/best512 with benchcontrol, blas with accelerate")
	count := flag.Int("rights", 4, "distinct vectors per cycle")
	seed := flag.Uint64("seed", 541, "input seed")
	order := flag.Uint64("order", 1421, "order seed")
	pairs := flag.Int("pairs", 6, "forward/reverse pairs")
	probe := flag.Duration("probe", 8*time.Millisecond, "duration of each reference probe")
	target := flag.Duration("target", 16*time.Millisecond, "target time per batch")
	flag.Parse()
	defer single.Start()()
	if *fitQueries != "" {
		runFit(*cases, *fitQueries, *fitRows, *seed, single.Schedule{Pairs: *pairs, Seed: *order, Probe: *probe, Target: *target})
		return
	}
	if *prep != "" {
		prepare(*cases, *count, *seed, single.Schedule{Pairs: *pairs, Seed: *order, Probe: *probe, Target: *target})
		return
	}
	out := single.NewOutput(os.Stdout, "case", "seed", "order_seed", "input_bytes", "scratch_bytes", "retained_bytes", "left_bytes", "right_bytes", "macs", "max_abs", "max_scaled", "rights", "cycles", "dot_available", "plan", "budget", "segments", "shortest", "longest", "widths", "relative_w", "relative_y", "population_rms", "zero_fraction")
	for j, spec := range strings.Split(*cases, ",") {
		data := load(spec, *seed, *count)
		start := time.Now()
		p := data.setup(strings.Split(*methods, ","))
		elapsed := time.Since(start)
		fmt.Fprintln(os.Stderr, p.name(), len(p.methods), "verified in", elapsed)
		sch := single.Schedule{Pairs: *pairs, Seed: *order + uint64(j), Probe: *probe, Target: *target}
		quality := make(map[string][]any)
		for k, v := range p.info {
			quality[k] = p.quality(v.v)
		}
		sch.Run(p.methods, func(s single.Sample) {
			r := p.info[s.Method]
			cycles := s.Reps
			s.Reps *= p.count
			b := int64(p.k)
			if s.Method == "blas" {
				b *= 4
			}
			fields := []any{p.name(), *seed, sch.Seed, r.bytes + b, 0, r.bytes + b*int64(p.count), r.bytes, b, p.m * p.k, r.maxAbs, r.maxScaled, p.count, cycles, lowbit.HasDot()}
			out.Add(s, append(fields, quality[s.Method]...)...)
		})
		out.Flush()
		runtime.GC()
	}
}
