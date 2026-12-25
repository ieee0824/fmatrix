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
	name   string
	fn     action
	kind   byte
	scalar int // integer operations per iteration (over both loops)
	width  int // destinations for the first set of 128 SDOTs, or zero
}

var tests = []test{
	{"dotOnly", dotOnly, 'B', 0, 8},
	{"macOnly", macOnly, 'M', 128, 0},
	{"addOnly", addOnly, 'A', 128, 0},
	{"vecOnly", vecOnly, 'V', 0, 0},
	{"macThenDot", macThenDot, 'M', 128, 8},
	{"dotThenMac", dotThenMac, 'M', 128, 8},
	{"macHalf", macHalf, 'M', 128, 8},
	{"macMix", macMix, 'M', 128, 8},
	{"addThenDot", addThenDot, 'A', 128, 8},
	{"dotThenAdd", dotThenAdd, 'A', 128, 8},
	{"addHalf", addHalf, 'A', 128, 8},
	{"addMix", addMix, 'A', 128, 8},
	{"vecThenDot", vecThenDot, 'V', 0, 8},
	{"dotThenVec", dotThenVec, 'V', 0, 8},
	{"vecHalf", vecHalf, 'V', 0, 8},
	{"vecMix", vecMix, 'V', 0, 8},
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
	// Integer operations are split equally over eight registers.
	reps := int32(n * t.scalar / len(want.ints))
	for j := range want.ints {
		switch t.kind {
		case 'M':
			want.ints[j] = reps * input.x * input.y
		case 'A':
			want.ints[j] = reps * (input.x << 2)
		}
	}
	for j := range want.vec {
		var count int
		if j < t.width {
			count = n * 128 / t.width
		}
		// The vector-only control needs another 128 SDOTs, into V8..V15.
		if t.kind == 'V' && j >= 8 {
			count += n * 16
		}
		for i := range 4 {
			for k := range 4 {
				want.vec[j][i] += int32(count) * int32(input.vector[i*4+k]) * int32(input.lanes[k])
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
	capacity := flag.Bool("capacity", false, "vary independent sums and the number of scalar operations")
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
	set, field := tests, "ops_per_side"
	if *capacity {
		set, field = capacityTests, "base_ops"
	}
	var dst sums
	var trials []single.Method
	for _, t := range set {
		for _, v := range []int{1, 7, *n} {
			t.check(v)
		}
		trials = append(trials, single.Method{Name: t.name, Run: func() { t.fn(&dst, &input, *n) }})
	}
	if *check {
		fmt.Println(len(set), *n)
		return
	}
	out := single.NewOutput(os.Stdout, "case", "order_seed", "loops", field)
	s := single.Schedule{Pairs: *pairs, Target: 8 * time.Millisecond, Probe: 5 * time.Millisecond, Seed: *order}
	s.Run(trials, func(r single.Sample) { out.Add(r, *n, *order, *n, 128*(*n)) })
	for _, t := range set {
		t.check(*n)
	}
	out.Flush()
}
