//go:build chainbench && !purego

package main

import (
	"fmatrix/internal/indexpanel"
	"fmatrix/internal/method4"
	"fmatrix/internal/single"
	"slices"
)

// Compare two label choices on identical addresses. Only the untimed
// Setup changes the row words. The table is rebuilt on every timed call.
// Conversion-only trials below allocate their real new plans as usual.
func localityTrials(p *problem, dst []int32, base, local, vector seriesPlan) []trial {
	var trials []trial
	shared := base.build().(*indexpanel.Quota)
	n := shared.WorkLen4()
	work := make([]uint32, n+1)
	run := func() {
		if err := shared.Mul4(dst, p.b, work[:n:n]); err != nil {
			panic(err)
		}
	}
	for _, s := range []seriesPlan{base, local} {
		src := s.ready.(*indexpanel.Quota)
		place := func() { shared.CopyQuotaRows(src) }
		check := func() {
			place()
			for i, x := range p.want {
				dst[i] = ^x
			}
			for i := range work {
				work[i] = 0xf7374c2a
			}
			run()
			if work[n] != 0xf7374c2a || !slices.Equal(dst, p.want) {
				panic(s.name)
			}
		}
		trials = append(trials, trial{method: single.Method{Name: s.name, Run: run, Setup: place}, check: check,
			left: shared.Bytes(), work: 4 * int64(n)})
	}
	for _, s := range []seriesPlan{base, local, vector} {
		var q method4.Plan
		setup := func() { q = s.build() }
		check := func() {
			setup()
			for i, x := range p.want {
				dst[i] = ^x
			}
			work[n] = 0xf7374c2a
			if err := q.Mul4(dst, p.b, work[:n:n]); err != nil || work[n] != 0xf7374c2a || !slices.Equal(dst, p.want) {
				panic(s.name)
			}
		}
		cap := max(1, min(2048, (24<<20)/s.estimate))
		trials = append(trials, trial{method: single.Method{Name: "setup-" + s.name, Run: setup, Cap: cap}, check: check,
			left: shared.Bytes(), work: 4 * int64(n)})
	}
	return trials
}
