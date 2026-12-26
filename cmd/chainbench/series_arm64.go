//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
	"fmatrix/internal/single"
	"fmt"
	"slices"
)

var quartetLabels = [...]string{"quartet", "overlap", "quartet-wide", "overlap-wide"}

var horizons = [...]int{1, 8, 16, 24, 32, 40, 64}

type seriesPlan struct {
	name     string
	build    func() method4.Plan
	estimate int
	ready    method4.Plan
	work     []uint32
}

func seriesTrials(p *problem, dst []int32, cols []byte, dense func() method4.Plan, mode string) []trial {
	m, k := p.m, p.k
	locality := mode == "row-locality"
	parts := mode == "row-part-series"
	lookup := mode == "row-lookup-pack" || mode == "row-lookup-series"
	circle := mode == "row-circle-pack" || mode == "row-circle-series"
	adjacent := mode == "row-adj-short" || mode == "row-adj-long" || mode == "row-adj-pack" || mode == "row-adj-gap" || mode == "row-adj-nine"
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
	if adjacent {
		lengths = []int{1, 4, 8, 12}
		if mode == "row-adj-gap" {
			lengths = []int{2, 3, 5, 6, 7}
		} else if mode == "row-adj-nine" {
			lengths = []int{9, 10, 11}
		} else if mode == "row-adj-long" {
			lengths = []int{16, 24, 32, 64}
		}
		est := m*16 + (128 << 10)
		specs = append(specs[:3:3],
			seriesPlan{name: "vector6", build: func() method4.Plan { return must(indexpanel.PackQuotaVector(cols, m, k, 16)) }, estimate: est},
			seriesPlan{name: "eight", build: func() method4.Plan { return must(indexpanel.PackNested(cols, m, k, 16, 8, false)) }, estimate: est},
			seriesPlan{name: "adjacent", build: func() method4.Plan { return must(indexpanel.PackAdjacent(cols, m, k, 16, true)) }, estimate: est})
		if mode == "row-adj-pack" {
			lengths = []int{1}
			specs = append(specs[3:], seriesPlan{name: "adjacent-go", build: func() method4.Plan { return must(indexpanel.PackAdjacent(cols, m, k, 16, false)) }, estimate: est})
		}
	}
	if circle {
		lengths = []int{1, 2, 3, 6, 9, 16, 64}
		est := m*16 + (128 << 10)
		specs = []seriesPlan{specs[0], specs[2],
			{name: "adjacent", build: func() method4.Plan { return must(indexpanel.PackAdjacent(cols, m, k, 16, true)) }, estimate: est},
			{name: "circle", build: func() method4.Plan { return must(indexpanel.PackCircle(cols, m, k, 16, true)) }, estimate: est}}
		if mode == "row-circle-pack" {
			lengths = []int{1}
			specs = append(specs[2:], seriesPlan{name: "circle-go", build: func() method4.Plan { return must(indexpanel.PackCircle(cols, m, k, 16, false)) }, estimate: est})
		}
	}
	if mode == "row-circle-ten-pack" {
		lengths = []int{1}
		est := m*16 + (128 << 10)
		specs = []seriesPlan{
			{name: "ten", build: func() method4.Plan { return must(indexpanel.PackTen(cols, m, k, 16)) }, estimate: est},
			{name: "circle", build: func() method4.Plan { return must(indexpanel.PackCircle(cols, m, k, 16, true)) }, estimate: est},
			{name: "circle-go", build: func() method4.Plan { return must(indexpanel.PackCircle(cols, m, k, 16, false)) }, estimate: est},
			{name: "circle10", build: func() method4.Plan { return must(indexpanel.PackCircleTen(cols, m, k, 16)) }, estimate: est}}
	}
	if mode == "row-quartet-pack" {
		lengths = []int{1}
		est := m*16 + (128 << 10)
		specs = []seriesPlan{
			{name: "circle", build: func() method4.Plan { return must(indexpanel.PackCircle(cols, m, k, 16, true)) }, estimate: est},
			{name: "circle10", build: func() method4.Plan { return must(indexpanel.PackCircleTen(cols, m, k, 16)) }, estimate: est}}
		for j, label := range quartetLabels {
			specs = append(specs, seriesPlan{name: label, build: func() method4.Plan { return must(indexpanel.PackCircleFour(cols, m, k, 16, j&1 != 0, j >= 2)) }, estimate: est})
		}
	}
	if lookup {
		lengths = []int{1, 4, 16, 32, 64}
		est := m*16 + (128 << 10)
		encoder := indexpanel.NewQuartetLookup()
		plain := seriesPlan{name: "circle", build: func() method4.Plan { return must(indexpanel.PackCircle(cols, m, k, 16, true)) }, estimate: est}
		fast := seriesPlan{name: "lookup", build: func() method4.Plan { return must(encoder.Pack(cols, m, k, 16, true)) }, estimate: est}
		if mode == "row-lookup-pack" {
			lengths = []int{1}
			specs = []seriesPlan{plain,
				{name: "overlap-wide", build: func() method4.Plan { return must(indexpanel.PackCircleFour(cols, m, k, 16, true, true)) }, estimate: est},
				{name: "lookup-go", build: func() method4.Plan { return must(encoder.Pack(cols, m, k, 16, false)) }, estimate: est},
				{name: "lookup-first", build: func() method4.Plan { return must(indexpanel.NewQuartetLookup().Pack(cols, m, k, 16, true)) }, estimate: est}, fast}
		} else {
			specs = []seriesPlan{specs[0], specs[2], plain, fast}
		}
	}
	if parts {
		lengths = []int{1, 16, 32, 64, 128, 256}
		est := m*16 + (128 << 10)
		specs = append(specs[:3:3],
			seriesPlan{name: "local6", build: func() method4.Plan { return must(indexpanel.PackQuotaVector(cols, m, k, 16)) }, estimate: est},
			seriesPlan{name: "radius", build: func() method4.Plan { return must(indexpanel.PackRadiusVector(cols, m, k, 16)) }, estimate: est},
			seriesPlan{name: "part4", build: func() method4.Plan { return must(indexpanel.PackFragments(cols, m, k, 16, 4)) }, estimate: est})
	}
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
	rhs := make([][512]int8, lengths[len(lengths)-1])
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
	if mode == "row-adj-pack" || mode == "row-circle-pack" || mode == "row-circle-ten-pack" || mode == "row-quartet-pack" || mode == "row-lookup-pack" {
		return setupSeriesTrials(p, dst, specs)
	}
	if locality {
		all = localityTrials(p, dst, specs[2], specs[3], specs[4])
	}
	for _, count := range lengths {
		for _, ready := range []bool{false, true} {
			for _, s := range specs {
				if locality && (ready || s.name == "local6" && count != 24) {
					continue
				}
				if adjacent || circle || lookup || parts {
					// Charge the new representations their full left setup.
					// All legacy controls are available from the start.
					control := s.name == "dense" || s.name == "direct16" || s.name == "match-one"
					if ready != control && !(parts && s.name == "part4") {
						continue
					}
				} else if ready && count != 64 && s.name != "direct16" {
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

func setupSeriesTrials(p *problem, dst []int32, specs []seriesPlan) []trial {
	var trials []trial
	for _, s := range specs {
		var q method4.Plan
		setup := func() { q = s.build() }
		n := len(s.work) - 1
		check := func() {
			setup()
			for i, x := range p.want {
				dst[i] = ^x
			}
			s.work[n] = 0x771b212a
			if err := q.Mul4(dst, p.b, s.work[:n:n]); err != nil || s.work[n] != 0x771b212a || !slices.Equal(dst, p.want) {
				panic(s.name)
			}
		}
		cap := max(1, min(2048, (24<<20)/s.estimate))
		trials = append(trials, trial{method: single.Method{Name: "setup-" + s.name, Run: setup, Cap: cap}, check: check,
			left: s.ready.Bytes(), work: int64(n * 4)})
	}
	return trials
}
