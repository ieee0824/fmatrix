// Package benchpair runs host experiments with changing right matrices.
// Call single.Start before checking or timing an experiment.
package benchpair

import (
	"fmatrix/internal/single"
	"fmt"
	"io"
	"math/rand/v2"
	"time"
)

const Changes = 4

type Job struct {
	Name, Group string
	M, K, N     int // N=0 denotes a setup job
	Methods     func() []single.Method
}

// Run uses the same balanced schedule as the long sumbench experiment.
// Jobs are copied before shuffling. The seed determines the job order
// and all pair orders. Smoke traces cannot pass the full roster check.
func Run(w, log io.Writer, jobs []Job, seed uint64, smoke bool) {
	cfg := single.Schedule{Pairs: 12, Target: 50 * time.Millisecond, Probe: 50 * time.Millisecond}
	rng := rand.New(rand.NewPCG(seed, 9601))
	jobs = append([]Job(nil), jobs...)
	if len(jobs) == 0 {
		panic("empty roster")
	}
	rng.Shuffle(len(jobs), func(i, j int) { jobs[i], jobs[j] = jobs[j], jobs[i] })
	if smoke {
		jobs = jobs[:min(2, len(jobs))]
		cfg.Pairs, cfg.Target, cfg.Probe = 2, time.Millisecond, time.Millisecond
	}
	out := single.NewOutput(w, "phase", "series", "job", "case", "group", "m", "k", "n", "per_rep", "order_seed")
	for i, j := range jobs {
		phase, count := "product", Changes
		if j.N == 0 {
			phase, count = "setup", 1
		}
		fmt.Fprintln(log, i+1, "/", len(jobs), phase, j.Name, j.N)
		cfg.Seed = rng.Uint64()
		cfg.Run(j.Methods(), func(s single.Sample) {
			out.Add(s, phase, seed, i, j.Name, j.Group, j.M, j.K, j.N, count, cfg.Seed)
		})
		out.Flush()
	}
}
