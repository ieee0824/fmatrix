// Package benchpair runs host experiments with changing right matrices.
// Call single.Start before checking or timing an experiment.
package benchpair

import (
	"fmatrix/internal/single"
	"fmt"
	"io"
	"math/rand/v2"
	"slices"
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
	run(w, log, nil, jobs, seed, smoke, "")
}

func run(w, log, health io.Writer, jobs []Job, seed uint64, smoke bool, anchor string) {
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
		methods := j.Methods()
		emit := func(s single.Sample) {
			out.Add(s, phase, seed, i, j.Name, j.Group, j.M, j.K, j.N, count, cfg.Seed)
		}
		if health == nil {
			cfg.Run(methods, emit)
		} else {
			checkLoad(health, phase, seed, i, j, smoke)
			cfg.RunMatched(methods, anchor, emit)
		}
		out.Flush()
	}
}

// RunMatched adds a shared-calibration duplicate. Before each job a
// separate probe measures dispersion. A failing last attempt still
// runs every method and is visible in the raw log.
func RunMatched(w, log, health io.Writer, jobs []Job, seed uint64, smoke bool, anchor string) {
	if anchor == "" || health == nil {
		panic("missing matched options")
	}
	fmt.Fprintln(health, "phase,series,job,case,n,attempt,index,reps,wall_ns")
	run(w, log, health, jobs, seed, smoke, anchor)
}

func settled(samples [32]time.Duration) bool {
	sorted := samples
	slices.Sort(sorted[:])
	return sorted[3] > 0 && float64(sorted[28]) <= 1.10*float64(sorted[3])
}
func checkLoad(w io.Writer, phase string, seed uint64, index int, j Job, smoke bool) {
	target := 20 * time.Millisecond
	if smoke {
		target = 50 * time.Microsecond
	}
	for attempt := range 4 {
		reps, window := single.ReferenceWindow(target)
		for t, v := range window {
			if _, err := fmt.Fprintf(w, "%s,%d,%d,%s,%d,%d,%d,%d,%d\n", phase, seed, index, j.Name, j.N, attempt, t, reps, v.Nanoseconds()); err != nil {
				panic(err)
			}
		}
		if settled(window) {
			return
		}
	}
}
