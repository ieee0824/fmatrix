//go:build chainbench && !purego

// Command overlapbench compares independent scalar and SIMD accumulators.
// It deliberately measures no memory accesses in the loop bodies.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"golang.org/x/sys/cpu"

	"fmatrix/internal/single"
)

type operands struct {
	vector, lanes [16]int8
	x, y          int32
}

type sums struct {
	ints [8]int32
	vec  [16][4]int32
}

type action func(dst *sums, src *operands, n int)

//go:noescape
func dotOnly(dst *sums, src *operands, n int)

//go:noescape
func macOnly(dst *sums, src *operands, n int)

//go:noescape
func addOnly(dst *sums, src *operands, n int)

//go:noescape
func vecOnly(dst *sums, src *operands, n int)

//go:noescape
func macThenDot(dst *sums, src *operands, n int)

//go:noescape
func dotThenMac(dst *sums, src *operands, n int)

//go:noescape
func macHalf(dst *sums, src *operands, n int)

//go:noescape
func macMix(dst *sums, src *operands, n int)

//go:noescape
func addThenDot(dst *sums, src *operands, n int)

//go:noescape
func dotThenAdd(dst *sums, src *operands, n int)

//go:noescape
func addHalf(dst *sums, src *operands, n int)

//go:noescape
func addMix(dst *sums, src *operands, n int)

//go:noescape
func vecThenDot(dst *sums, src *operands, n int)

//go:noescape
func dotThenVec(dst *sums, src *operands, n int)

//go:noescape
func vecHalf(dst *sums, src *operands, n int)

//go:noescape
func vecMix(dst *sums, src *operands, n int)

type test struct {
	name string
	fn   action
	kind byte
	dot  bool
}

var tests = []test{
	{"dotOnly", dotOnly, 'B', true},
	{"macOnly", macOnly, 'M', false},
	{"addOnly", addOnly, 'A', false},
	{"vecOnly", vecOnly, 'V', false},
	{"macThenDot", macThenDot, 'M', true},
	{"dotThenMac", dotThenMac, 'M', true},
	{"macHalf", macHalf, 'M', true},
	{"macMix", macMix, 'M', true},
	{"addThenDot", addThenDot, 'A', true},
	{"dotThenAdd", dotThenAdd, 'A', true},
	{"addHalf", addHalf, 'A', true},
	{"addMix", addMix, 'A', true},
	{"vecThenDot", vecThenDot, 'V', true},
	{"dotThenVec", dotThenVec, 'V', true},
	{"vecHalf", vecHalf, 'V', true},
	{"vecMix", vecMix, 'V', true},
}

var input = operands{
	vector: [16]int8{-2, 3, 11, -5, 6, 2, -1, -7, 5, 0, 12, -3, -4, 8, 11, 6},
	lanes:  [16]int8{3, -5, 7, -2, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12},
	x:      7, y: -3,
}

func (t test) check(n int) {
	var got, want sums
	for j := range got.ints {
		got.ints[j] = 1
	}
	for j := range got.vec {
		for i := range got.vec[j] {
			got.vec[j][i] = 1
		}
	}
	src := input
	t.fn(&got, &src, n)
	// 128 operations per loop iteration, divided equally among 8
	// independent destinations. Each side occurs exactly n*128 times.
	reps := int32(n * 16)
	for j := range want.ints {
		switch t.kind {
		case 'M':
			want.ints[j] = reps * input.x * input.y
		case 'A':
			want.ints[j] = reps * (input.x << 2)
		}
	}
	for j := range want.vec {
		if j < 8 && !t.dot || j >= 8 && t.kind != 'V' {
			continue
		}
		for i := range 4 {
			for k := range 4 {
				want.vec[j][i] += reps * int32(input.vector[i*4+k]) * int32(input.lanes[k])
			}
		}
	}
	if got != want || src != input {
		panic(fmt.Sprintf("%s n=%d: got %v, want %v", t.name, n, got, want))
	}
}

func main() {
	order := flag.Uint64("order", 1, "permutation seed")
	n := flag.Int("n", 4096, "iterations in each of the two loops")
	pairs := flag.Int("pairs", 24, "forward/reverse pairs")
	check := flag.Bool("check", false, "check every output without timing")
	flag.Parse()
	if (*n != 4096 && *n != 128) || *pairs < 1 || flag.NArg() != 0 {
		flag.Usage()
		os.Exit(2)
	}
	if !cpu.ARM64.HasASIMDDP {
		panic("ASIMDDP required")
	}
	defer single.Start()()
	var dst sums
	var trials []single.Method
	for _, t := range tests {
		for _, v := range []int{1, 7, *n} {
			t.check(v)
		}
		trials = append(trials, single.Method{Name: t.name, Run: func() { t.fn(&dst, &input, *n) }})
	}
	if *check {
		fmt.Println(len(tests), *n)
		return
	}
	out := single.NewOutput(os.Stdout, "case", "order_seed", "loops", "ops_per_side")
	s := single.Schedule{Pairs: *pairs, Target: 8 * time.Millisecond, Probe: 5 * time.Millisecond, Seed: *order}
	s.Run(trials, func(r single.Sample) { out.Add(r, *n, *order, *n, 128*(*n)) })
	for _, t := range tests {
		t.check(*n)
	}
	out.Flush()
}
