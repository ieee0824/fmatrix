//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
	"fmatrix/internal/single"
)

// Convert the PMM1 input to the common, sorted one-byte row representation
// once, outside all timers. No timed constructor receives a dense matrix.
func compactTrials(p *problem, dst []int32, add func(string, method4.Plan, error), mode string) []trial {
	m, k := p.m, p.k
	d := 0
	for _, x := range p.a[:k] {
		if x != 0 && x != 1 {
			panic("binary input required")
		}
		d += int(x)
	}
	if d == 0 || k > 256 {
		panic("unsupported compact benchmark")
	}
	cols := make([]byte, 0, m*d)
	for i := range m {
		for j, x := range p.a[i*k : (i+1)*k] {
			if x == 1 {
				cols = append(cols, byte(j))
			} else if x != 0 {
				panic("binary input required")
			}
		}
		if len(cols) != (i+1)*d {
			panic("row degree changed")
		}
	}
	dense := func() method4.Plan {
		a := make([]int8, m*k)
		for i := range m {
			last := -1
			for _, j := range cols[i*d : (i+1)*d] {
				if int(j) <= last || int(j) >= k {
					panic("invalid column")
				}
				a[i*k+int(j)] = 1
				last = int(j)
			}
		}
		q, err := method4.Prepare("dense", a, m, k)
		if err != nil {
			panic(err)
		}
		return q
	}
	switch mode {
	case "row-joint", "row-joint-pack":
		return jointTrials(p, dst, cols, dense, add, mode == "row-joint-pack")
	case "row-windows", "row-window-pack", "row-rivals", "row-rival-pack", "row-offsets", "row-offset-pack", "row-used", "row-used-pack",
		"row-phases", "row-phase-pack", "row-union", "row-union-pack", "row-few", "row-few-pack", "row-pivot", "row-pivot-pack", "row-bitstream", "row-bitstream-pack", "row-gpr", "row-wrap", "row-rounded", "row-rounded-pack", "row-projection", "row-projection-pack", "row-holes", "row-holes-pack", "row-verified", "row-verified-pack", "row-spans", "row-spans-pack", "row-mobility", "row-mobility-pack", "row-emit", "row-emit-pack", "row-residue", "row-residue-pack", "row-join", "row-join-pack", "row-repair", "row-repair-pack", "row-width", "row-width-pack":
		return windowTrials(p, dst, cols, dense, add, mode)
	case "row-triples", "row-triple-pack", "row-triple-parts", "row-split", "row-split-pack":
		return tripleTrials(p, dst, cols, dense, add, mode)
	case "row-intervals", "row-interval-grid", "row-interval-pack", "row-shapes", "row-shape-grid", "row-shape-pack":
		return intervalTrials(p, dst, cols, dense, add, mode)
	case "row-series", "row-locality", "row-adj-short", "row-adj-gap", "row-adj-nine", "row-adj-long", "row-adj-pack", "row-circle-pack", "row-circle-series", "row-circle-ten-pack", "row-quartet-pack", "row-lookup-pack", "row-lookup-series", "row-part-series":
		return seriesTrials(p, dst, cols, dense, mode)
	}
	direct := func() method4.Plan {
		q, err := indexpanel.DirectPositions(cols, m, k, d)
		if err != nil {
			panic(err)
		}
		return q
	}
	compact := func() method4.Plan {
		q, _, err := indexpanel.PackPositions(cols, m, k, d)
		if err != nil {
			panic(err)
		}
		return q
	}
	if mode == "row-bands" || mode == "row-bands-pack" || mode == "row-band-fast" || mode == "row-band-build" || mode == "row-fragments" || mode == "row-fragments-pack" {
		return bandTrials(p, dst, cols, dense, add, mode)
	}
	add("dense", dense(), nil)
	if mode == "row-transfer" || mode == "row-dual" || mode == "row-quartet" {
		match, err := indexpanel.PackMatched(cols, m, k, d, indexpanel.MatchSingle)
		add("match-one", match, err)
		circ, err := indexpanel.PackCircle(cols, m, k, d, true)
		add("circle", circ, err)
		short, err := indexpanel.PackCircleTen(cols, m, k, d)
		if mode == "row-quartet" {
			if err != nil {
				panic(err)
			}
			add("vector", short.Transfer(2), nil)
			for j, name := range quartetLabels {
				x, err := indexpanel.PackCircleFour(cols, m, k, d, j&1 != 0, j >= 2)
				add(name, x, err)
			}
			return nil
		}
		add("circle10", short, err)
		if mode == "row-dual" {
			add("vector", short.Transfer(2), nil)
			add("dual", short.Transfer(4), nil)
			add("dual-alt", short.Transfer(5), nil)
			return nil
		}
		for j, name := range []string{"wide", "vector", "integer"} {
			add(name, short.Transfer(j+1), nil)
		}
		return nil
	}
	if mode == "row-eleven" || mode == "row-nested" || mode == "row-ten" || mode == "row-adjacent" || mode == "row-circle" || mode == "row-circle-ten" || mode == "row-holdout" || mode == "row-grid" {
		unrolled, err := indexpanel.DirectPositions16(cols, m, k, d)
		add("direct16", unrolled, err)
		match, err := indexpanel.PackMatched(cols, m, k, d, indexpanel.MatchSingle)
		add("match-one", match, err)
		local, err := indexpanel.PackQuotaVector(cols, m, k, d)
		add("local6", local, err)
		if mode == "row-holdout" || mode == "row-grid" {
			circ, err := indexpanel.PackCircle(cols, m, k, d, true)
			if err != nil {
				panic(err)
			}
			add("circle2", circ.Schedule(1), nil)
			if mode == "row-grid" {
				rad, err := indexpanel.PackRadiusVector(cols, m, k, d)
				add("radius", rad, err)
				parts, err := indexpanel.PackFragments(cols, m, k, d, 4)
				add("part4", parts, err)
				return nil
			}
			for i, label := range []string{"quartet-wide", "overlap-wide"} {
				q, err := indexpanel.PackCircleFour(cols, m, k, d, i == 1, true)
				add(label, q, err)
			}
			return nil
		}
		if mode == "row-circle-ten" {
			ten, err := indexpanel.PackTen(cols, m, k, d)
			add("ten", ten, err)
			circ, err := indexpanel.PackCircle(cols, m, k, d, true)
			add("circle", circ, err)
			add("circle2", circ.Schedule(1), nil)
			short, err := indexpanel.PackCircleTen(cols, m, k, d)
			add("circle10", short, err)
			return nil
		}
		if mode == "row-circle" {
			adj, err := indexpanel.PackAdjacent(cols, m, k, d, true)
			if err != nil {
				panic(err)
			}
			add("adjacent2", adj.Schedule(1), nil)
			circ, err := indexpanel.PackCircle(cols, m, k, d, true)
			if err != nil {
				panic(err)
			}
			add("circle2", circ.Schedule(1), nil)
			return nil
		}
		if mode == "row-adjacent" {
			full, err := indexpanel.PackNested(cols, m, k, d, 8, false)
			add("eight", full, err)
			q, err := indexpanel.PackAdjacent(cols, m, k, d, true)
			add("adjacent", q, err)
			add("adjacent2", q.Schedule(1), nil)
			add("interleaved", q.Schedule(2), nil)
			return nil
		}
		if mode == "row-nested" {
			for i, label := range []string{"seven", "eight"} {
				full, err := indexpanel.PackNested(cols, m, k, d, i+7, false)
				add(label, full, err)
				short, err := indexpanel.PackNested(cols, m, k, d, i+7, true)
				add(label+"11", short, err)
			}
			return nil
		}
		ranked, err := indexpanel.PackEleven(cols, m, k, d)
		add("eleven", ranked, err)
		order, err := indexpanel.PackOrderEleven(cols, m, k, d)
		add("order11", order, err)
		if mode == "row-ten" {
			ten, err := indexpanel.PackTen(cols, m, k, d)
			add("ten", ten, err)
		}
		return nil
	}
	add("direct8", direct(), nil)
	if mode == "row-compact" {
		x, _, err := indexpanel.CompareColored(p.a, m, k, indexpanel.DefaultBudget)
		add("panel-four", x.Plain4, err)
		add("group-four", x.Group4, nil)
		add("group-byte", x.Group8, nil)
	}
	type constructor struct {
		name     string
		prepare  func() method4.Plan
		estimate int
	}
	specs := []constructor{
		{"setup-dense", dense, 3 * m * k},
		{"setup-direct8", direct, m * d},
	}
	if mode == "row-quota" {
		unrolled, err := indexpanel.DirectPositions16(cols, m, k, d)
		add("direct16", unrolled, err)
		match := func() method4.Plan {
			q, err := indexpanel.PackMatched(cols, m, k, d, indexpanel.MatchSingle)
			if err != nil {
				panic(err)
			}
			return q
		}
		add("match-one", match(), nil)
		specs = append(specs, constructor{"setup-matched", match, m*d + (128 << 10)})
		for i, name := range []string{"quota5", "quota6"} {
			f := func() method4.Plan {
				q, err := indexpanel.PackQuota(cols, m, k, d, i+5)
				if err != nil {
					panic(err)
				}
				return q
			}
			add(name, f(), nil)
			specs = append(specs, constructor{"setup-" + name, f, m*d + (128 << 10)})
		}
	} else if mode == "row-match" {
		fixed, err := indexpanel.Pack(p.a, m, k, indexpanel.Minimum)
		add("panel-four", fixed, err)
		recovered, _, err := indexpanel.PackTiled(cols, m, k, d, indexpanel.Narrow)
		add("narrow", recovered, err)
		for layout, name := range []string{"matched", "match-cols", "match-one"} {
			f := func() method4.Plan {
				q, err := indexpanel.PackMatched(cols, m, k, d, indexpanel.MatchLayout(layout))
				if err != nil {
					panic(err)
				}
				return q
			}
			add(name, f(), nil)
			if layout == 0 {
				specs = append(specs, constructor{"setup-matched", f, m*d + (128 << 10)})
			}
		}
	} else {
		add("compact", compact(), nil)
		specs = append(specs, constructor{"setup-compact", compact, m*d + (128 << 10)})
	}
	if mode == "row-spread" {
		spread := func() method4.Plan {
			q, _, err := indexpanel.PackSpread(cols, m, k, d)
			if err != nil {
				panic(err)
			}
			return q
		}
		add("spread", spread(), nil)
		specs = append(specs, constructor{"setup-spread", spread, m*d + (128 << 10)})
		for layout, name := range []string{"overlap", "transposed", "narrow"} {
			f := func() method4.Plan {
				q, _, err := indexpanel.PackTiled(cols, m, k, d, indexpanel.Layout(layout))
				if err != nil {
					panic(err)
				}
				return q
			}
			add(name, f(), nil)
			if layout == 0 {
				specs = append(specs, constructor{"setup-overlap", f, m*d + (128 << 10)})
			}
		}
	}
	var setup []trial
	for _, spec := range specs {
		q := spec.prepare()
		left, words := q.Bytes(), q.WorkLen4()
		run := func() { q = spec.prepare() }
		check := func() {
			if q.Bytes() != left || q.WorkLen4() != words {
				panic("changed setup layout")
			}
			for i, w := range p.want {
				dst[i] = ^w
			}
			if err := q.Mul4(dst, p.b, make([]uint32, words)); err != nil {
				panic(err)
			}
			verify(p, dst, 0, spec.name)
		}
		method := single.Method{Name: spec.name, Run: run, Cap: max(1, min(2048, (24<<20)/spec.estimate))}
		setup = append(setup, trial{method: method, check: check, left: left, work: 4 * int64(words)})
	}
	return setup
}
