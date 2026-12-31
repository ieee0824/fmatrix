package main

import (
	"fmt"
	"math/rand/v2"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type longCase struct {
	rectCase
	source string
}

func longCases() []longCase {
	var all []longCase
	for i, tag := range []string{"", "-a", "-b"} {
		for pos, k := range []int{2047, 2048, 2895, 2895} {
			source := "uniform"
			if pos == 3 {
				source = "rich"
			}
			c := rectCase{fmt.Sprintf("%s-%d%s", source, k, tag), 256, k, 256, []uint64{22553, 23553, 24553}[i]}
			all = append(all, longCase{c, source})
		}
	}
	return append(all, longCase{rectCase{"positive-2895", 256, 2895, 256, 0}, "positive"})
}

func (c longCase) draw() *rowData {
	if c.m < 1 || c.n < 1 || c.k < 1 || c.k > widePair.low {
		panic("long shape")
	}
	g := rand.New(rand.NewPCG(c.seed, uint64(c.k)))
	draw := func(size int) []int8 {
		x := make([]int8, size)
		for i := range x {
			switch c.source {
			case "uniform":
				x[i] = int8(g.IntN(3)) - 1
			case "positive":
				x[i] = 1
			case "rich":
				switch v := g.IntN(40); {
				case v < 19:
					x[i] = -1
				case v >= 21:
					x[i] = 1
				}
			default:
				panic("unknown input distribution")
			}
		}
		return x
	}
	r := &rowData{m: c.m, k: c.k, n: c.n, a: draw(c.m * c.k)}
	for j := range r.b {
		r.b[j] = draw(c.k * c.n)
	}
	r.reference()
	return r
}

var longMethods func(*rowData) []single.Method

func longJobs() []benchpair.Job {
	if longMethods == nil || single.BLASSequence == nil {
		panic("-long needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range longCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "long", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return longMethods(c.draw()) }})
	}
	return jobs
}
