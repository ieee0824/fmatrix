// Command budget compares unrestricted ordered group sizes with the
// earlier single-size-per-level search. Counts only, no timing.
package main

import (
	"encoding/csv"
	"flag"
	"fmt"
	"os"

	"fmatrix/factorgrid"
)

func must(err error) {
	if err != nil {
		panic(err)
	}
}
func check(ok bool) {
	if !ok {
		panic("budget verification failed")
	}
}

type writer struct{ *csv.Writer }

func (w writer) row(v ...any) {
	a := make([]string, len(v))
	for i, x := range v {
		a[i] = fmt.Sprint(x)
	}
	must(w.Write(a))
}

func (w writer) compare(d, b int, s, checks uint64) {
	level, err := factorgrid.DesignMergeTranspose(d, s)
	must(err)
	plan, err := factorgrid.DesignMergeBudget(d, b, s)
	must(err)
	trial, err := factorgrid.OptimizeMergeSplits(d, b, plan.Lower, checks)
	must(err)
	check(plan.Splits <= s && plan.Lower <= plan.Cover && plan.Cover <= plan.Lower+1)
	check(trial.PriceLower <= trial.Lower && trial.Lower <= trial.Splits)
	lower := plan.Lower
	if trial.Lower > s {
		lower++
	}
	h := plan.Hierarchy
	if trial.Splits <= s && (trial.Cover < plan.Cover || trial.Cover == plan.Cover && trial.Splits <= plan.Splits) {
		h = trial.Hierarchy
	}
	_, z, err := factorgrid.RejoinMergeHierarchy(d, h, factorgrid.MergeJoinMinimax)
	must(err)
	check(z.Splits <= s && z.Width <= b && lower <= z.Cover && z.Cover <= plan.Cover)
	width := 0
	for _, x := range level.Degrees {
		width = max(width, x)
	}
	if width <= b {
		check(lower <= level.Cover)
	}
	w.row(d, s, b, level.Cover, level.Splits, width, plan.Lower, plan.Cover, plan.Splits,
		trial.PriceLower, trial.Lower, trial.Splits, trial.Exact(), lower, z.Cover, z.Splits,
		z.Width, z.Pieces, z.BeforeHeight, z.Height)
}

func (w writer) curve(d, b int, checks uint64) {
	first, err := factorgrid.MergeDegreeCoverRatio(d, b)
	must(err)
	last, err := factorgrid.MergeDegreeCoverRatio(d, 2)
	must(err)
	w.row("active", "maxdegree", "target", "price_lower", "lower", "splits", "exact", "cover", "degree", "price_num", "price_den", "mod", "residue", "recovered", "band_checks", "balanced", "pieces", "height_before", "height", "flat_height", "flat_splits", "ends_height", "ends_splits")
	for c := first; c <= last; c++ {
		x, e := factorgrid.OptimizeMergeSplits(d, b, c, checks)
		if e == factorgrid.ErrMergeLimit {
			continue
		}
		must(e)
		_, t, e := factorgrid.RejoinMergeHierarchy(d, x.Hierarchy, factorgrid.MergeJoinMinimax)
		must(e)
		_, v, e := factorgrid.RejoinMergeHierarchy(d, x.Hierarchy, factorgrid.MergeJoinFlat)
		must(e)
		_, u, e := factorgrid.RejoinMergeHierarchy(d, x.Hierarchy, factorgrid.MergeJoinEnds)
		must(e)
		check(t.BeforeCover == x.Cover && t.BeforeSplits == x.Splits && x.Cover <= c)
		check(t.Cover <= c && t.Splits <= x.Splits && x.Lower <= t.Splits && x.PriceLower <= x.Lower)
		w.row(d, b, c, x.PriceLower, x.Lower, x.Splits, x.Exact(), x.Cover, x.Degree, x.Num, x.Den, x.Modulus, x.Residue, x.Recovered,
			x.BandChecks, x.Balanced, t.Pieces, t.BeforeHeight, t.Height, v.Height, v.Splits, u.Height, u.Splits)
	}
}

func main() {
	curve := flag.Int("curve", 0, "positive leaf count for a sweep over target reverse ratios")
	cap := flag.Int("degree", 16384, "maximum group degree")
	checks := flag.Uint64("checks", 0, "optional integer repair budget (zero selects the default)")
	flag.Parse()
	if *curve < 0 || *cap < 2 || flag.NArg() != 0 {
		panic("invalid arguments")
	}
	w := writer{csv.NewWriter(os.Stdout)}
	if *curve > 0 {
		w.curve(*curve, *cap, *checks)
	} else {
		w.row("active", "budget", "maxdegree", "level_cover", "level_splits", "level_degree",
			"initial_lower", "initial_cover", "initial_splits", "price_lower", "split_lower", "attained",
			"split_exact", "lower", "cover", "splits", "degree", "pieces", "height_before", "height")
		for _, d := range []int{8, 16, 21, 32, 42, 64, 96, 128, 256, 512, 596, 1024, 2048, 4096, 8192, 16384, 32768, 65536, 262144, 1000000} {
			for _, s := range []int{d - 1, 3 * d / 2, 2 * d, 3 * d, 4 * d, 8 * d, 16 * d} {
				w.compare(d, *cap, uint64(s), *checks)
			}
		}
	}
	w.Flush()
	must(w.Error())
}
