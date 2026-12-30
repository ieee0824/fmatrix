package main

import (
	"fmt"
	"os"
	"time"

	"fmatrix/internal/single"
)

type variant struct {
	name    string
	run     func(*input) scores
	terms   int
	symbols int
	vectors int
	exact   bool
}

func measure(data sample, x []input, seed uint64, long bool) {
	p := compile(&data.b)
	s := shorten(&data.b)
	d := expand(&data.b)
	n := len(s.code)
	cases := []variant{
		{"dense", d.dot, features, 0, features, true},
		{"stream", data.b.streamed, features, features, 0, true},
		{"indexed", p.indexed, features, features, n, true},
		{"grouped", p.grouped, n, features, n, false},
		{"compact", s.compact, n, features + n, 0, false},
		{"duplicate", d.dot, features, 0, features, true},
	}
	output := single.NewOutput(os.Stdout, "case", "order_seed", "images", "products", "index_bytes", "coefficient_bytes", "fp_exact")
	sink := make([]byte, len(x))
	index := map[string]variant{}
	run := func(phase string, offset uint64) {
		var tasks []single.Method
		for _, v := range cases {
			index[v.name] = v
			predict := v.run
			batch := func() {
				for i := range x {
					r := predict(&x[i])
					sink[i] = byte(r.decision())
				}
			}
			if phase == "image" {
				batch = func() {
					for i := range x {
						vec := encode(data.x[i*pixels : (i+1)*pixels])
						r := predict(&vec)
						sink[i] = byte(r.decision())
					}
				}
			}
			tasks = append(tasks, single.Method{Name: v.name, Run: batch})
		}
		config := single.Schedule{Pairs: 8, Target: 20 * time.Millisecond, Probe: 4 * time.Millisecond, Seed: seed + offset}
		if long {
			config.Pairs = 12
			config.Target = 50 * time.Millisecond
			config.Probe = 50 * time.Millisecond
		}
		config.Run(tasks, func(r single.Sample) {
			v := index[r.Method]
			output.Add(r, phase, config.Seed, len(x), v.terms*classes, v.symbols, classes*8*v.vectors, v.exact)
		})
		output.Flush()
		hits := 0
		for i, v := range sink {
			if v == data.y[i] {
				hits++
			}
		}
		if hits != 9535 {
			panic("timing result")
		}
		fmt.Fprintln(os.Stderr, phase, "final hits", hits)
	}
	run("score", 0)
	run("image", 1)
}
