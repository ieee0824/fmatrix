package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var roomMethods func(*rowData) []single.Method

func roomCases() []rectCase {
	var out []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{1024, 1536, 1920, 2047} {
			out = append(out, rectCase{fmt.Sprintf("room-%d%s", k, tag), 1440, k, 1440, []uint64{121553, 122553, 123553}[i]})
		}
	}
	return out
}

func roomJobs() []benchpair.Job {
	if roomMethods == nil || single.BLASSequence == nil {
		panic("-room needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range roomCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "room", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return roomMethods(drawRows(c)) }})
	}
	return jobs
}
