//go:build darwin || linux

package main

import (
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"time"

	"fmatrix/internal/single"
	"fmatrix/internal/tritdense"
)

// One billed operation prepares the left exactly once and consumes it.
// The output and workspace are reusable; a row-major A is already available.
type burstCase struct {
	shape
	uses int
}

func (b burstCase) id() string { return fmt.Sprintf("%s-u%d", b.shape.id(), b.uses) }

func bursts() []burstCase {
	var out []burstCase
	add := func(k, n int, uses ...int) {
		for _, u := range uses {
			out = append(out, burstCase{shape{"burst", 240, k, n}, u})
		}
	}
	add(128, 2, 1, 4, 8, 12, 14, 15, 16, 24, 32, 40, 43, 44, 48, 64, 128)
	add(1024, 2, 1, 4, 8, 16, 24, 32, 64, 128, 256)
	add(12288, 2, 4, 8, 10, 11, 12, 16, 32, 64, 128, 256, 305, 306, 384, 512)
	add(65408, 2, 4, 6, 7, 8, 16, 32, 64, 128)
	for _, k := range []int{128, 1024, 12288, 65408} {
		add(k, 1, 1, 8, 16, 32, 64, 128)
	}
	return out
}

func burstEngines(x *input) []*engine {
	m, k, n := x.m, x.k, x.n
	c := make([]int32, m*n)
	raw := &engine{name: "row8", left: int64(len(x.a)), c: c}
	raw.run = func(i int) { must(tritdense.MulRows(c, x.a, x.right(i), m, k, n)) }
	raw.batch = func(reps int) {
		for range reps {
			for i := range rights {
				raw.run(i)
			}
		}
	}
	same := *raw
	same.name = "sameread"
	method, base, alt := "b48", "b16", "tile8"
	if n == 1 {
		method, base, alt = "s30", "s10", "vec8"
		if k == 128 {
			alt = "pinned"
		}
	}
	fast := stripEngine(x, method, map[string]*engine{base: stripEngine(x, base, nil)})
	return []*engine{raw, &same, fast, build(x, "dense"), build(x, alt)}
}

func burstMethod(e *engine, uses int) single.Method {
	if uses < 1 {
		panic("invalid use count")
	}
	f := single.Method{Name: e.name}
	if e.pack != nil {
		f.Cap = e.method("pack").Cap
	}
	f.Run = func() {
		if e.pack != nil {
			e.pack()
		}
		for j := range uses {
			e.run(j % rights)
		}
	}
	return f
}

func verifyBurst(x *input, e *engine, f single.Method, uses int) {
	e.verify(x)
	for i := range e.c {
		e.c[i] = 0x7fffffff
	}
	f.Run()
	if !slices.Equal(e.c, x.want[(uses-1)%rights]) {
		panic(fmt.Sprintf("bad final product %s/%s after %d uses", x.id(), e.name, uses))
	}
}

func runBursts(phase string, seed, series uint64, pairs int, target, probe time.Duration) {
	if phase != "verify" && phase != "mul" {
		panic("use verify or mul for the complete burst")
	}
	out := single.NewOutput(os.Stdout, "case", "band", "m", "k", "n", "uses", "seed", "order_seed", "series", "phase", "per_rep", "left_B", "work_B", "sha256")
	cases := bursts()
	order := rand.New(rand.NewPCG(series, seed)).Perm(len(cases))
	for _, ix := range order {
		b := cases[ix]
		x := makeInput(b.shape, seed)
		es := burstEngines(x)
		byName := map[string]*engine{}
		group := make([]single.Method, len(es))
		for j, e := range es {
			byName[e.name] = e
			group[j] = burstMethod(e, b.uses)
			verifyBurst(x, e, group[j], b.uses)
		}
		if phase == "verify" {
			continue
		}
		orderSeed := series*971 + uint64(ix)
		sch := single.Schedule{Pairs: pairs, Target: target, Probe: probe, Seed: orderSeed}
		sch.Run(group, func(sample single.Sample) {
			e := byName[sample.Method]
			out.Add(sample, b.id(), b.band, b.m, b.k, b.n, b.uses, seed, orderSeed, series, phase, 1, e.left, e.scratch, x.digest)
		})
		for j, e := range es {
			verifyBurst(x, e, group[j], b.uses)
		}
		out.Flush()
	}
	fmt.Fprintln(os.Stderr, "verified", len(cases), "complete bursts")
}
