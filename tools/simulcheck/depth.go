package main

import (
	"math/rand/v2"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

type rectCase struct {
	name    string
	m, k, n int
	seed    uint64
}

var rectCases = []rectCase{
	{"depth-96", 128, 96, 128, 553},
	{"depth-128", 128, 128, 128, 553},
	{"depth-144", 128, 144, 128, 553},
	{"depth-160", 128, 160, 128, 553},
	{"depth-168", 128, 168, 128, 553},
	{"depth-176", 128, 176, 128, 553},
	{"depth-192", 128, 192, 128, 553},
	{"depth-160-a", 128, 160, 128, 5553},
	{"depth-160-b", 128, 160, 128, 6553},
}

func (c rectCase) inputs() (six, [benchpair.Changes]six) {
	g := rand.New(rand.NewPCG(c.seed, uint64(c.k)))
	draw := func(size int) (data six) {
		for i := range data {
			data[i] = make([]int8, size)
			for j := range data[i] {
				data[i][j] = int8(g.IntN(3)) - 1
			}
		}
		return
	}
	a := draw(c.m * c.k)
	var b [benchpair.Changes]six
	for j := range b {
		b[j] = draw(c.k * c.n)
	}
	return a, b
}

var overlapCases = []rectCase{
	{"depth-160", 128, 160, 128, 553},
	{"depth-168", 128, 168, 128, 553},
	{"depth-176", 128, 176, 128, 553},
	{"depth-184", 128, 184, 128, 553},
	{"depth-192", 128, 192, 128, 553},
	{"depth-176-a", 128, 176, 128, 7553},
	{"depth-176-b", 128, 176, 128, 8553},
}

var rectMethods func(rectCase, bool) []single.Method
var postMethods func(rectCase) []single.Method

var postCases = []rectCase{
	{"depth-176", 128, 176, 128, 553},
	{"depth-184", 128, 184, 128, 553},
	{"depth-192", 128, 192, 128, 553},
	{"depth-200", 128, 200, 128, 553},
	{"depth-208", 128, 208, 128, 553},
	{"depth-184-a", 128, 184, 128, 9553},
	{"depth-184-b", 128, 184, 128, 10553},
	{"depth-192-a", 128, 192, 128, 9553},
	{"depth-192-b", 128, 192, 128, 10553},
}

func depthJobs(overlap bool) []benchpair.Job {
	if rectMethods == nil || single.SGEMM == nil {
		panic("-depth and -overlap need GOEXPERIMENT=simd with -tags accelerate")
	}
	cases, group := rectCases, "depth"
	if overlap {
		cases, group = overlapCases, "overlap"
	}
	var jobs []benchpair.Job
	for _, c := range cases {
		jobs = append(jobs, benchpair.Job{
			Name: c.name, Group: group, M: c.m, K: c.k, N: c.n,
			Methods: func() []single.Method { return rectMethods(c, overlap) },
		})
	}
	return jobs
}
