// Command schedules measures split counts and checks design bounds
// without generating any matrix. It is not a timing experiment.
package main

import (
	"encoding/csv"
	"fmt"
	"math/big"
	"os"

	"fmatrix/factorgrid"
)

func main() {
	out := csv.NewWriter(os.Stdout)
	write := func(x ...any) {
		v := make([]string, len(x))
		for i, s := range x {
			v[i] = fmt.Sprint(s)
		}
		if e := out.Write(v); e != nil {
			panic(e)
		}
	}
	write("active", "budget", "scale", "floor_splits", "floor_num", "floor_den", "floor_widths", "grid_splits", "grid_num", "grid_den", "lower_num", "lower_den", "grid_widths", "grid_states", "grid_edges", "certified", "best_splits", "num", "den", "widths", "quotients", "updates", "prefixes", "pruned", "edges", "completed", "forward_cover", "reverse_cover", "reverse_splits", "reverse_widths", "reverse_num", "reverse_den", "reverse_states", "reverse_trials")
	for _, d := range []int{8, 16, 21, 32, 42, 64, 96, 128, 256, 512, 596, 1024, 2048, 4096, 8192, 16384, 32768, 65536, 262144, 1000000} {
		for _, s := range []int{d - 1, 3 * d / 2, 2 * d, 3 * d, 4 * d, 8 * d, 16 * d} {
			a, e := factorgrid.DesignMergeSchedule(d, uint64(s))
			if e != nil {
				panic(e)
			}
			z, e := factorgrid.OptimizeMergeSchedule(d, uint64(s), 0)
			if e != nil {
				panic(e)
			}
			if a.Num/a.Den != z.Num/z.Den || z.Splits > uint64(s) || a.Splits > z.Splits {
				panic("integer pass")
			}
			r, e := factorgrid.DesignMergeTranspose(d, uint64(s))
			if e != nil {
				panic(e)
			}
			c, e := factorgrid.MergeScheduleTransposeRatio(d, z.Degrees)
			if e != nil {
				panic(e)
			}
			t, e := factorgrid.MergeScheduleTransposeRatio(d, r.Degrees)
			if e != nil || t != r.Cover || r.Cover > c || r.Splits > uint64(s) || c == r.Cover && r.Splits > z.Splits {
				panic("reverse reconstruction")
			}
			best := new(big.Rat).SetFrac(new(big.Int).SetUint64(z.Num), new(big.Int).SetUint64(z.Den))
			other := new(big.Rat).SetFrac(new(big.Int).SetUint64(r.Num), new(big.Int).SetUint64(r.Den))
			if other.Cmp(best) < 0 || other.Cmp(best) == 0 && r.Splits < z.Splits {
				panic("forward reconstruction")
			}
			for _, L := range []int{1, 4, 16, 64, 256, 1024} {
				q, e := factorgrid.RefineMergeSchedule(d, uint64(s), L)
				if e != nil {
					panic(e)
				}
				verify(z, q, L)
				write(d, s, L, a.Splits, a.Num, a.Den, a.Degrees, q.Splits, q.Num, q.Den, q.LowerNum, q.LowerDen, q.Degrees, q.States, q.Transitions, q.Exact(), z.Splits, z.Num, z.Den, z.Degrees, z.Quotients, z.Updates, z.Prefixes, z.Pruned, z.Transitions, z.Completions, c, r.Cover, r.Splits, r.Degrees, r.Num, r.Den, r.States, r.Trials)
			}
		}
	}
	out.Flush()
	if e := out.Error(); e != nil {
		panic(e)
	}
}

func verify(z factorgrid.MergeDesignSearch, q factorgrid.MergeDesignBounds, L int) {
	rat := func(a, b uint64) *big.Rat {
		return new(big.Rat).SetFrac(new(big.Int).SetUint64(a), new(big.Int).SetUint64(b))
	}
	best, lo, hi := rat(z.Num, z.Den), rat(q.LowerNum, q.LowerDen), rat(q.Num, q.Den)
	if best.Cmp(lo) < 0 || best.Cmp(hi) > 0 || new(big.Rat).Sub(hi, lo).Cmp(big.NewRat(1, int64(L))) >= 0 {
		panic("unverified bracket")
	}
	if q.Exact() && (best.Cmp(hi) != 0 || z.Splits > q.Splits) {
		panic("tie")
	}
	for _, v := range []factorgrid.MergeDesign{z.MergeDesign, q.MergeDesign} {
		n, r, e := factorgrid.MergeScheduleWorstRatio(v.Active, v.Degrees)
		if e != nil || rat(n, r).Cmp(rat(v.Num, v.Den)) != 0 {
			panic("reconstruction")
		}
	}
}
