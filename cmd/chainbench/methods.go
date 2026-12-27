package main

import (
	"fmt"
	"runtime"
	"slices"

	"fmatrix/internal/single"
	"fmatrix/panel"
)

type trial struct {
	products int // override input count for a timed series
	checksum uint32
	method   single.Method
	check    func()
	left     int
	work     int64
	groups   int
	tags     int
	codes    func() string
}

func verify(p *problem, dst []int32, i int, name string) {
	if !slices.Equal(dst, p.expected(i)) {
		panic(fmt.Sprintf("%s wrong answer at product %d", name, i))
	}
}

func prepare(p *problem, format panel.Format) *panel.Plan {
	q, err := panel.Prepare(p.a, p.m, p.k, format)
	if err != nil {
		panic(err)
	}
	return q
}

func integer(p *problem, first bool, dst []int32, name string, format panel.Format) trial {
	q := prepare(p, format)
	s, err := q.Sizes(p.n)
	if err != nil {
		panic(err)
	}
	w := s.Make()
	one := func(i int) {
		a := q
		if first {
			a = prepare(p, format)
		}
		if err := a.Mul(dst, p.right(i), p.n, w); err != nil {
			panic(err)
		}
	}
	f := single.Method{Name: name, Run: func() {
		for i := range p.count {
			one(i)
		}
	}}
	check := func() {
		for i := range p.count {
			for j, v := range p.expected(i) {
				dst[j] = ^v
			}
			one(i)
			verify(p, dst, i, name)
		}
	}
	check()
	if first {
		var a, b runtime.MemStats
		runtime.ReadMemStats(&a)
		f.Run()
		runtime.ReadMemStats(&b)
		f.Cap = max(1, int((16<<20)/max(1, b.TotalAlloc-a.TotalAlloc)))
	}
	storage := q.Storage()
	return trial{method: f, check: check, left: storage.Bytes, work: s.Bytes(), tags: storage.OrderBytes}
}

func blas(p *problem) trial {
	if single.SGEMM == nil || !p.exactFloat() {
		panic("need single-thread Accelerate and exact sums")
	}
	a, b, c := make([]float32, len(p.a)), make([]float32, len(p.b)), make([]float32, p.m*p.n)
	for j, v := range p.a {
		a[j] = float32(v)
	}
	for j, v := range p.b {
		b[j] = float32(v)
	}
	batch := single.BLASSequence(c, a, b, p.m, p.k, p.n, p.k, false, p.count)
	checkOne := func(i int) {
		for j, v := range p.expected(i) {
			if float32(v) != c[j] {
				panic("SGEMM answer")
			}
		}
	}
	check := func() {
		for i := range p.count {
			for j, v := range p.expected(i) {
				c[j] = float32(^v)
			}
			single.SGEMM(c, a, b[i*p.k*p.n:], p.m, p.k, p.n, p.k)
			checkOne(i)
		}
		batch(1)
		checkOne(p.count - 1)
	}
	return trial{method: single.Method{Name: "sgemm", Run: func() { batch(1) }, Batch: batch}, check: check, left: 4 * len(a), work: -1}
}

// Keep validation, help and dispatch in sync as studies are added.
var compactModes = []string{
	"row-compact", "row-spread", "row-match", "row-quota", "row-series",
	"row-locality", "row-eleven", "row-pack", "row-24", "row-nested",
	"row-ten", "row-adjacent", "row-adj-pack", "row-adj-short", "row-adj-gap",
	"row-adj-nine", "row-circle", "row-circle-pack", "row-circle-series", "row-circle-ten",
	"row-circle-ten-pack", "row-transfer", "row-dual", "row-quartet", "row-quartet-pack",
	"row-lookup-pack", "row-lookup-series", "row-holdout", "row-bands", "row-bands-pack",
	"row-band-fast", "row-band-build", "row-adj-long", "row-fragments", "row-fragments-pack",
	"row-grid", "row-part-series",
	"row-intervals", "row-interval-grid", "row-interval-pack",
	"row-shapes", "row-shape-grid", "row-shape-pack",
	"row-triples", "row-triple-pack", "row-triple-parts",
	"row-split", "row-split-pack",
	"row-windows", "row-window-pack", "row-rivals", "row-rival-pack", "row-offsets", "row-offset-pack", "row-used", "row-used-pack",
	"row-phases", "row-phase-pack", "row-union", "row-union-pack", "row-few", "row-few-pack", "row-pivot", "row-pivot-pack", "row-bitstream", "row-bitstream-pack", "row-gpr", "row-wrap", "row-rounded", "row-rounded-pack", "row-projection", "row-projection-pack", "row-holes", "row-holes-pack", "row-verified", "row-verified-pack", "row-ragged", "row-ragged-pack", "row-tail", "row-tail-pack", "row-biaxis", "row-biaxis-pack", "row-biguard-pack", "row-streams", "row-streams-pack", "row-colex", "row-colex-pack", "row-mirror", "row-mirror-pack", "row-shelf", "row-shelf-pack", "row-overlay", "row-overlay-pack", "row-translate", "row-translate-pack", "row-priced", "row-priced-pack", "row-fence", "row-fence-pack", "row-paint", "row-paint-pack", "row-routes", "row-routes-pack", "row-partial", "row-partial-pack", "row-inside", "row-inside-pack", "row-fold-pack", "row-radix", "row-radix-pack", "row-axis", "row-axis-pack", "row-digits", "row-digits-pack", "row-cartesian", "row-cartesian-pack", "row-livecut", "row-livecut-pack", "row-recut", "row-recut-pack", "row-compactcut-pack", "row-listcut-pack", "row-coltree", "row-coltree-pack", "row-blockfix", "row-blockfix-pack", "row-suffix", "row-suffix-pack", "row-code16", "row-code16-pack", "row-joint", "row-joint-pack", "row-lineage", "row-lineage-pack", "row-states", "row-states-pack", "row-spans", "row-spans-pack", "row-mobility", "row-mobility-pack", "row-emit", "row-emit-pack", "row-residue", "row-residue-pack", "row-join", "row-join-pack", "row-repair", "row-repair-pack", "row-width", "row-width-pack",
}

var contestModes = []string{
	"contest", "scans", "rebase", "raw", "joint",
	"scale", "cut", "share", "price", "offers",
	"bag", "mixbag", "guard", "cursor", "row-order",
	"row-shared", "row-public", "row-groups",
}

func contestMode(mode string) bool {
	return slices.Contains(contestModes, mode) || slices.Contains(compactModes, mode)
}

func methods(p *problem, mode string, accelerate bool) []trial {
	dst := make([]int32, p.m*p.n)
	if contestMode(mode) {
		return contestMethods(p, dst, mode)
	}
	if mode == "octets" || mode == "frames" || mode == "base8" {
		return octetMethods(p, dst, mode)
	}
	if mode == "core" || mode == "issue" {
		return schedules(p, dst, mode == "issue")
	}
	if mode == "zip" || mode == "cells" || mode == "pairs" {
		return zipMethods(p, dst, mode)
	}
	if mode == "confirm" {
		out := confirmation(p, dst)
		if accelerate {
			out = append(out, blas(p))
		}
		return out
	}
	var ts []trial
	for _, item := range []struct {
		name   string
		format panel.Format
	}{
		{"dense", panel.Dense}, {"csr", panel.CSR}, {"local-ops", panel.LocalOps},
		{"local-patch", panel.LocalPatch}, {"local-two", panel.LocalTwo}, {"local-chain", panel.LocalChain},
		{"local-two-bytes", panel.LocalTwoBytes}, {"local-chain-bytes", panel.LocalChainBytes},
	} {
		ts = append(ts, integer(p, mode == "first", dst, item.name, item.format))
	}
	if accelerate && mode != "first" {
		ts = append(ts, blas(p))
	}
	return ts
}
