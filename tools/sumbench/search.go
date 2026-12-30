package main

import (
	"encoding/csv"
	"fmt"
	"os"

	"fmatrix/factorgrid"
)

type searchTrial struct {
	sample
	e      []factorgrid.MergeTerm
	opt    factorgrid.MergeSearchOptions
	best   plan
	active int
	runs   []batch
	w      *csv.Writer
}

func searchCounts(mode string, data []sample) {
	w := csv.NewWriter(os.Stdout)
	header := []any{"case", "group", "m", "k", "nnz", "active", "exact"}
	var fields []any
	var trial func(searchTrial)
	switch mode {
	case "hierarchy":
		fields = []any{"limit", "budget", "method", "initial_lower", "initial_cover", "price_lower", "split_lower", "attained", "certified", "lower", "fits", "cover", "height", "pieces", "width", "splits", "rows", "symbols", "adds", "opt_reverse", "reverse_adds", "muls", "retained_B", "work_B"}
		trial = searchTrial.hierarchy
	case "footprint":
		fields = []any{"limit", "method", "refs", "runs", "bits", "index_B", "payload_B", "retained_B", "work1_B", "work4_B", "total1_B", "total4_B", "lower_B", "states"}
		trial = searchTrial.footprint
	case "tiers":
		fields = []any{"request", "width", "factor", "degrees", "by_level", "bottom", "other", "rows", "symbols", "splits", "adds", "muls", "retained_B", "work_B"}
		trial = searchTrial.tiers
	case "rotations":
		fields = []any{"seed", "request", "max_passes", "reach", "passes", "gaps", "states", "moves", "initial", "adds", "muls", "retained_B", "work_B"}
		trial = searchTrial.rotations
	case "excess":
		fields = []any{"allowance", "effective", "mandatory", "lower", "updates", "paid", "solved"}
		trial = searchTrial.excess
	case "schedules":
		fields = []any{"base", "budget", "method", "degrees", "splits", "num", "den", "lower_num", "lower_den", "initial", "adds", "muls", "retained_B", "work_B"}
		trial = searchTrial.schedules
	case "components":
		fields = []any{"request", "width", "count", "leaves", "widest", "pairs", "trivial", "factor", "splits", "component_exact", "adds", "muls", "retained_B", "work_B"}
		trial = searchTrial.components
	case "rounded":
		fields = []any{"P", "Q", "core", "dense", "checks", "lower", "adds", "muls", "retained_B", "work_B"}
		trial = searchTrial.rounded
	case "tapes":
		fields = []any{"method", "adds", "muls", "payload_B", "retained_B", "work1_B", "work4_B", "named", "refs", "headers", "index_bits", "candidates", "edges", "extra", "upper", "shared_products", "live", "peak", "leaves", "atoms", "reuses", "tail", "atom_B", "reuse_B", "actions"}
		trial = searchTrial.tapes
	case "runs":
		fields = []any{"limit", "price", "runs", "widest", "expanded", "skipped", "trials", "cost", "refs", "index_bits", "payload_B", "retained_B", "work1_B", "work4_B"}
		trial = searchTrial.runTapes
	case "stages":
		fields = []any{"limit", "shared_price", "price", "groups", "widest", "expanded", "trials", "runs", "out_expanded", "out_trials", "base_cost", "cost", "refs", "index_bits", "payload_B", "retained_B", "work1_B", "work4_B"}
		trial = searchTrial.stages
	case "reverse":
		fields = []any{"method", "budget", "splits", "degrees", "num", "den", "cover", "adds", "opt_reverse", "reverse_adds", "muls", "retained_B", "work_B"}
		trial = searchTrial.reverse
	case "encoding":
		fields = []any{"method", "adds", "muls", "index_B", "payload_B", "retained_B", "work1_B", "work4_B", "refs", "index_bits", "reads", "skipped_stores", "runs", "lower_B", "fallback"}
		trial = searchTrial.encoding
	case "live":
		fields = []any{"radius", "effective", "states", "checks", "before", "after", "before_area", "area", "travel", "moved", "order_B", "indices_B", "retained_B", "work_B", "tail"}
		trial = searchTrial.live
	case "capacity":
		fields = []any{"shared", "products", "full_slots", "no_reuse", "one", "lower2", "upper2", "lower4", "upper4", "first", "early", "first_area", "early_area", "eligible", "advanced", "detached"}
		trial = searchTrial.capacity
	default:
		panic("unknown search")
	}
	record(w, append(header, fields...)...)
	for _, d := range data {
		e := sparseTerms(d)
		count := make([]int, d.m)
		active := make([]bool, d.k)
		for _, x := range e {
			count[x.Row]++
		}
		n := 0
		for _, x := range e {
			if count[x.Row] > 1 && !active[x.Col] {
				n++
				active[x.Col] = true
			}
		}
		trial(searchTrial{d, e, factorgrid.MergeSearchOptions{Gates: 2 * len(d.a)}, mergePlan(d, "tree"), n, []batch{queries(d, 1), queries(d, 4)}, w})
		w.Flush()
		die(w.Error())
		fmt.Fprintln(os.Stderr, "verified", mode, d.name)
	}
}

func (s searchTrial) record(fields ...any) {
	record(s.w, append([]any{s.name, s.group, s.m, s.k, len(s.e), s.active, s.best.adds}, fields...)...)
}

func (s searchTrial) verify(p *factorgrid.MergeTree) int {
	v := p.Stats()
	check(v.Multiplies == s.best.muls && v.Additions >= s.best.adds, s.name+" arithmetic counts")
	for _, q := range s.runs {
		q.method(s.name, plan{mul: p.Mul, fixed: true, words: p.WorkLen()})
	}
	return v.Additions
}

func (s searchTrial) tiers() {
	for _, b := range []int{2, 3, 4, 5, 8, 16, 32, 64} {
		p, z, e := factorgrid.CompileMergeTiers(s.e, s.m, s.k, b, s.opt)
		die(e)
		add := s.verify(p)
		first, sum := 0, 0
		for i, x := range z.ByLevel {
			if i == 0 {
				first = x
			}
			sum += x
		}
		a, d, e := factorgrid.MergeTierWorstRatio(s.active, b)
		die(e)
		check(z.Active == s.active && sum == add && first <= s.best.adds && uint64(add)*d <= a*uint64(s.best.adds) && a <= d*uint64(z.Factor), s.name+" tier bound")
		check(z.Rows <= len(s.e) && z.Symbols <= 2*len(s.e), s.name+" tier work")
		s.record(b, z.Width, z.Factor, z.Degrees, z.ByLevel, first, add-first, z.Rows, z.Symbols, z.Splits, add, s.best.muls, p.RetainedBytes(), 8*p.WorkLen())
	}
}

func (s searchTrial) rotations() {
	for j, mode := range []factorgrid.MergeMode{factorgrid.MergeBalanced, factorgrid.MergeGuarded, factorgrid.MergePrefix} {
		name := []string{"balanced", "guard", "prefix"}[j]
		start := -1
		for _, reach := range []int{1, 3, 7} {
			old := len(s.e)
			for _, passes := range []int{1, 3} {
				opt := factorgrid.MergeRotationOptions{MergeSearchOptions: s.opt, Reach: reach, Passes: passes, Seed: mode}
				p, z, e := factorgrid.CompileMergeRotations(s.e, s.m, s.k, opt)
				die(e)
				add := s.verify(p)
				if start < 0 {
					start = z.Initial
				}
				check(s.active == z.Active && add == z.Final && add <= z.Initial && z.Initial == start && add <= old, s.name+" rotated bounds")
				check(z.Gaps <= uint64(z.Passes*len(s.e)) && z.States <= uint64(z.Active*z.Passes*(2*z.Reach+1)), s.name+" rotated work")
				s.record(name, reach, passes, z.Reach, z.Passes, z.Gaps, z.States, z.Moves, z.Initial, add, s.best.muls, p.RetainedBytes(), 8*p.WorkLen())
				old = add
			}
		}
	}
}

func (s searchTrial) excess() {
	prev := 0
	for _, b := range []int{0, 1, 3, 7, 15, 31} {
		p, z, e := factorgrid.CompileMergeExcess(s.e, s.m, s.k, b, s.opt)
		solved := 0
		check(z.Active == s.active && prev <= z.Lower && z.Mandatory <= z.Lower && z.Lower <= s.best.adds && z.Updates <= len(s.e), s.name+" bound")
		prev = z.Lower
		if e == factorgrid.ErrMergeExcess {
			check(p == nil && z.Lower > z.Mandatory+b, s.name+" infeasible")
		} else {
			die(e)
			add := s.verify(p)
			check(add == s.best.adds && add == z.Lower && add <= z.Mandatory+b, s.name+" excess optimum")
			solved = 1
		}
		s.record(b, z.Budget, z.Mandatory, z.Lower, z.Updates, z.Paid, solved)
	}
}

func (s searchTrial) schedules() {
	for _, base := range []int{3, 4, 6, 8} {
		p, z, e := factorgrid.CompileMergeGrowth(s.e, s.m, s.k, base, s.opt)
		die(e)
		initial := s.verify(p)
		check(z.Active == s.active, s.name+" active")
		byGrowth := factorgrid.MergeDesign{Active: s.active, Degrees: z.Degrees, Splits: z.Splits}
		byGrowth.Num, byGrowth.Den, e = factorgrid.MergeScheduleWorstRatio(s.active, z.Degrees)
		die(e)
		floor, e := factorgrid.DesignMergeSchedule(s.active, z.Splits)
		die(e)
		near, e := factorgrid.RefineMergeSchedule(s.active, z.Splits, 4)
		die(e)
		exact, e := factorgrid.OptimizeMergeSchedule(s.active, z.Splits, 0)
		die(e)
		check(exact.Num*near.LowerDen >= near.LowerNum*exact.Den && floor.Num/floor.Den == exact.Num/exact.Den, s.name+" design bracket")
		for i, a := range []factorgrid.MergeDesign{byGrowth, floor, near.MergeDesign, exact.MergeDesign} {
			name := []string{"growth", "integer", "refined", "optimal"}[i]
			opt := factorgrid.MergeScheduleOptions{MergeSearchOptions: s.opt, Reach: 3, Passes: 3}
			plan, v, e := factorgrid.CompileMergeSchedule(s.e, s.m, s.k, a.Degrees, opt)
			die(e)
			add := s.verify(plan)
			x := v.Rotation.Initial
			check(v.Splits == a.Splits && v.Splits <= z.Splits && v.Active == s.active && v.Rotation.Final == add && add <= x && (i != 0 || initial == x), s.name+" schedule plan")
			check(uint64(x)*a.Den <= uint64(s.best.adds)*a.Num && exact.Num*a.Den <= a.Num*exact.Den, s.name+" schedule ratio")
			s.record(base, z.Splits, name, a.Degrees, a.Splits, a.Num, a.Den, near.LowerNum, near.LowerDen, x, add, s.best.muls, plan.RetainedBytes(), 8*plan.WorkLen())
		}
	}
}
