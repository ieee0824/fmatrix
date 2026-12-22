// Command rowbench compares two ways to generate and consume all result
// rows. Both methods receive exactly the same immutable compressed plan.
package main

import (
	"flag"
	"fmatrix/internal/single"
	"fmt"
	"os"
	"runtime"
	"strings"
	"time"
)

type consumer func(int, []float32) bool
type generate func(consumer)
type method struct {
	name string
	run  generate
	work int64
	live int
}

func exposure(values []float64, op string) consumer {
	switch op {
	case "edges":
		return func(i int, x []float32) bool {
			values[i] = float64(x[0]) + float64(x[len(x)-1])
			return true
		}
	case "norm2":
		return func(i int, x []float32) bool {
			var a, b, c, d float64
			for len(x) >= 4 {
				u, v, w, z := float64(x[0]), float64(x[1]), float64(x[2]), float64(x[3])
				a += u * u
				b += v * v
				c += w * w
				d += z * z
				x = x[4:]
			}
			for _, v := range x {
				a += float64(v) * float64(v)
			}
			values[i] = a + b + c + d
			return true
		}
	}
	panic("unknown consumer")
}

func (s shape) validate(f generate) {
	pos := 0
	f(func(i int, x []float32) bool {
		if i != pos || len(x) != s.n {
			panic("wrong row order or length")
		}
		pos++
		for j, y := range x {
			if y != s.expected(i, j) {
				panic(fmt.Sprintf("wrong entry (%d,%d): %g", i, j, y))
			}
		}
		return true
	})
	if pos != s.m {
		panic("missing rows")
	}
}

func measure(out *single.Output, spec string, ops []string, mode string, sched single.Schedule) {
	s := parse(spec)
	p := s.plan()
	rows := p.Rows()
	var methods []method
	if mode != "stream" {
		if s.m*s.n > 1<<28 {
			panic("dense output above 1 GiB; use -mode stream")
		}
		d := make([]float32, s.m*s.n)
		mark := make([]uint64, p.MergeWords())
		methods = append(methods, method{"full", func(yield consumer) {
			p.MulMerged(d, mark)
			for i := range s.m {
				yield(i, d[i*s.n:(i+1)*s.n])
			}
		}, int64(len(d))*4 + int64(len(mark))*8, s.m})
	}
	if mode != "full" {
		buf, mark := make([]float32, rows.BufferLen()), make([]uint64, rows.ScratchWords())
		methods = append(methods, method{"stream", func(yield consumer) {
			if !rows.Visit(buf, mark, yield) {
				panic("early termination")
			}
		}, int64(len(buf))*4 + int64(len(mark))*8 + rows.IndexBytes(), rows.LiveRows()})
	}
	for _, mt := range methods {
		s.validate(mt.run)
	}
	for j, op := range ops {
		results := make([]float64, s.m)
		consume := exposure(results, op)
		tasks := []single.Method{}
		table := map[string]method{}
		for _, mt := range methods {
			table[mt.name] = mt
			tasks = append(tasks, single.Method{Name: mt.name, Run: func() { mt.run(consume) }})
		}
		sched.Seed += uint64(j)
		sched.Run(tasks, func(x single.Sample) {
			v := table[x.Method]
			out.Add(x, op+"-"+spec, 20261223, sched.Seed, p.RetainedBytes(), v.work,
				p.Stats().Products, v.live, 8*int64(s.m), int64(s.m)*int64(s.n), true)
		})
		out.Flush()
		fmt.Fprintln(os.Stderr, op, spec, "sinks", results[0], results[len(results)-1])
	}
}

func main() {
	cases := flag.String("cases", "step:512,wide:1024", "comma separated step shapes or wide:q")
	ops := flag.String("ops", "norm2,edges", "row consumers")
	mode := flag.String("mode", "both", "full, stream or both")
	count := flag.Int("pairs", 8, "random permutations followed by their reverses")
	target := flag.Duration("target", 16*time.Millisecond, "target batch duration")
	probe := flag.Duration("probe", 4*time.Millisecond, "target probe duration")
	order := flag.Uint64("order", 92360, "timing seed")
	flag.Parse()
	if *mode != "full" && *mode != "stream" && *mode != "both" {
		panic("invalid mode")
	}
	defer single.Start()()
	out := single.NewOutput(os.Stdout, "case", "seed", "order_seed", "input_bytes", "scratch_bytes", "products", "live_rows", "consumer_bytes", "elements", "fp_exact")
	for i, spec := range strings.Split(*cases, ",") {
		sched := single.Schedule{Pairs: *count, Target: *target, Probe: *probe, Seed: *order + 2*uint64(i)}
		measure(out, spec, strings.Split(*ops, ","), *mode, sched)
		runtime.GC()
	}
}
