//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
	"fmatrix/internal/single"
	"fmt"
	"slices"
)

var horizons = [...]int{1, 8, 16, 24, 32, 40, 64}

type seriesPlan struct {
	name     string
	build    func() method4.Plan
	estimate int
	ready    method4.Plan
	work     []uint32
}

func seriesTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, locality bool) []trial {
	m, k := p.m, p.k
	if k != 128 || len(cols) != m*16 || len(p.b) != 512 {
		panic("series needs 16 of 128")
	}
	must := func(q method4.Plan, err error) method4.Plan {
		if err != nil {
			panic(err)
		}
		return q
	}
	specs := []seriesPlan{
		{name: "dense", build: dense, estimate: 3 * m * k},
		{name: "direct16", build: func() method4.Plan { return must(indexpanel.DirectPositions16(cols, m, k, 16)) }, estimate: m * 16},
		{name: "match-one", build: func() method4.Plan { return must(indexpanel.PackMatched(cols, m, k, 16, indexpanel.MatchSingle)) }, estimate: m*16 + (128 << 10)},
		{name: "quota6", build: func() method4.Plan { return must(indexpanel.PackQuota(cols, m, k, 16, 6)) }, estimate: m*16 + (128 << 10)},
	}
	lengths := horizons[:]
	if locality {
		lengths = []int{1, 4, 8, 16, 24, 32}
		// Keep the dense, direct and original quota controls.
		specs = []seriesPlan{specs[0], specs[1], specs[3],
			{name: "local6", build: func() method4.Plan { return must(indexpanel.PackQuotaLocal(cols, m, k, 16)) }, estimate: m*16 + (128 << 10)},
			{name: "vector6", build: func() method4.Plan { return must(indexpanel.PackQuotaVector(cols, m, k, 16)) }, estimate: m*16 + (128 << 10)},
		}
	}
	for i := range specs {
		s := &specs[i]
		s.ready = s.build()
		s.work = make([]uint32, s.ready.WorkLen4()+1)
	}
	// Every right entry has an odd stride modulo 256. Store each right
	// operand once. For each prefix keep only its final reference output.
	var rhs [64][512]int8
	answers := map[int][]int32{}
	want := make([]int32, 4*m)
	for t := range lengths[len(lengths)-1] {
		for j, x := range p.b {
			rhs[t][j] = x + int8(t*(2*j+1))
		}
		clear(want)
		for i := range m {
			for _, x := range cols[i*16 : i*16+16] {
				j := int(x) * 4
				for l := range 4 {
					want[i*4+l] += int32(rhs[t][j+l])
				}
			}
		}
		if t == 0 && !slices.Equal(want, p.want) {
			panic("original answer")
		}
		for _, s := range specs {
			for j, x := range want {
				dst[j] = ^x
			}
			n := len(s.work) - 1
			s.work[n] = 0xa143fe82
			if err := s.ready.Mul4(dst, rhs[t][:], s.work[:n:n]); err != nil || s.work[n] != 0xa143fe82 || !slices.Equal(dst, want) {
				panic(fmt.Sprintf("%s intermediate product %d", s.name, t+1))
			}
		}
		if slices.Contains(lengths, t+1) {
			answers[t+1] = slices.Clone(want)
		}
	}
	var all []trial
	if locality {
		all = localityTrials(p, dst, specs[2], specs[3], specs[4])
	}
	for _, count := range lengths {
		for _, ready := range []bool{false, true} {
			for _, s := range specs {
				if locality && (ready || s.name == "local6" && count != 24) {
					continue
				}
				if ready && count != 64 && s.name != "direct16" {
					continue
				}
				label := s.name
				cap := max(1, min(2048, (24<<20)/s.estimate))
				if ready {
					label += "-ready"
					cap = 0
				}
				label = fmt.Sprintf("%s-%02d", label, count)
				n := len(s.work) - 1
				run := func() {
					q := s.ready
					if !ready {
						q = s.build()
					}
					for t := range count {
						if err := q.Mul4(dst, rhs[t][:], s.work[:n:n]); err != nil {
							panic(err)
						}
					}
				}
				check := func() {
					want := answers[count]
					for j, x := range want {
						dst[j] = ^x
					}
					for j := range s.work {
						s.work[j] = 0xf730cb86
					}
					run()
					if s.work[n] != 0xf730cb86 || !slices.Equal(dst, want) {
						panic(label)
					}
				}
				all = append(all, trial{method: single.Method{Name: label, Run: run, Cap: cap}, check: check,
					left: s.ready.Bytes(), work: int64(n * 4), products: count})
			}
		}
	}
	return all
}
