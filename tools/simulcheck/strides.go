package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// Keep each half as one contiguous panel before assigning pairs
// to the five-trit byte layout. Pad only the unpaired last column.
func storeColumns(b []int8, k, n int) []byte {
	if k < 1 || n < 1 || len(b) != k*n {
		panic("column storage shape")
	}
	h := (n + 1) / 2
	src := make([]int8, 2*k*h)
	for i := range k {
		row := b[i*n:][:n]
		copy(src[i*h:][:h], row[:h])
		copy(src[(k+i)*h:][:h], row[h:])
	}
	return storeRows(src, 2*k, h).five
}

var stridesMethods func(*rowData) []single.Method

func stridesJobs(holdout bool) []benchpair.Job {
	if stridesMethods == nil || single.BLASSequence == nil {
		panic("-strides and -confirm need GOEXPERIMENT=simd and Accelerate")
	}
	group, seeds := "strides", [3]uint64{28553, 29553, 30553}
	if holdout {
		group, seeds = "confirm", [3]uint64{34553, 35553, 36553}
	}
	var jobs []benchpair.Job
	for i, tag := range []string{"", "-a", "-b"} {
		for _, n := range []int{768, 1001, 1024} {
			c := rectCase{fmt.Sprintf("%s-%d%s", group, n, tag), n, n, n, seeds[i]}
			jobs = append(jobs, benchpair.Job{Name: c.name, Group: group, M: n, K: n, N: n, Methods: func() []single.Method { return stridesMethods(drawRows(c)) }})
		}
	}
	return jobs
}
