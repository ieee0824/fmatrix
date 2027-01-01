package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var ninesMethods func(*rowData) []single.Method

func ninesCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, n := range []int{432, 864, 1536, 1728} {
			out = append(out, rectCase{fmt.Sprintf("nines-%d%s", n, tag), n, 512, n, []uint64{91553, 92553, 93553}[i] + uint64(n)})
		}
	}
	return out
}

func ninesJobs() []benchpair.Job {
	if ninesMethods == nil || single.BLASSequence == nil {
		panic("-nines needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range ninesCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "nines", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return ninesMethods(drawRows(c)) }})
	}
	return jobs
}
