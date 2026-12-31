package main

import (
	"fmt"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

var scatterMethods func(*rowData) []single.Method

func scatterCases() []rectCase {
	var cases []rectCase
	for i, tag := range []string{"", "-a", "-b"} {
		for _, k := range []int{192, 216, 220, 224, 228} {
			cases = append(cases, rectCase{fmt.Sprintf("scatter-%d%s", k, tag), 384, k, 384, []uint64{553, 13553, 14553}[i]})
		}
	}
	for i, tag := range []string{"", "-a", "-b"} {
		cases = append(cases, rectCase{"fresh-224" + tag, 384, 224, 384, []uint64{31553, 32553, 33553}[i]})
	}
	return cases
}

func scatterJobs() []benchpair.Job {
	if scatterMethods == nil || single.BLASSequence == nil {
		panic("-scatter needs GOEXPERIMENT=simd and Accelerate")
	}
	var jobs []benchpair.Job
	for _, c := range scatterCases() {
		jobs = append(jobs, benchpair.Job{Name: c.name, Group: "scatter", M: c.m, K: c.k, N: c.n, Methods: func() []single.Method { return scatterMethods(drawRows(c)) }})
	}
	return jobs
}

// Each group j reads the packed product at physical row 2*height+j.
// Keep exactly this row in group j, though not necessarily as its top
// digit. The other two rows never overlap any packed input.
func anchoredRows(weight []int, limit int) ([][3]int, bool) {
	if len(weight)%3 != 0 {
		panic("three row panels")
	}
	height := len(weight) / 3
	out := make([][3]int, height)
	var unused []int
	var extra []int
	for i := range out {
		rows := [3]int{i, i + height, i + 2*height}
		heavy := weight[rows[2]] > limit
		for d := 0; d < 2; d++ {
			if weight[rows[d]] <= limit {
				continue
			}
			if !heavy {
				// A local exchange leaves all destinations in this group.
				rows[d], rows[2] = rows[2], rows[d]
				heavy = true
			} else {
				extra = append(extra, rows[d])
			}
		}
		if !heavy {
			unused = append(unused, i)
		}
		out[i] = rows
	}
	if len(extra) > len(unused) {
		return nil, false
	}
	for j, row := range extra {
		i, d := row%height, row/height
		u := unused[j]
		// Move the excess heavy row to u's top, its original top
		// to digit d in u, and u's light row into the vacated slot.
		out[u][2], out[u][d], out[i][d] = row, out[u][2], out[u][d]
	}
	return out, true
}

// The first level that covers the maximum row weight allows the most
// rows in the low digits. All later levels require at least as many
// top positions, so failure here is final for this list.
func selectLevel(weights []int, levels []digitLimits) (digitLimits, [][3]int) {
	peak := 0
	for _, v := range weights {
		peak = max(peak, v)
	}
	for _, d := range levels {
		if peak > d.high {
			continue
		}
		groups, ok := anchoredRows(weights, d.low)
		if ok {
			return d, groups
		}
		break
	}
	return digitLimits{}, nil
}
