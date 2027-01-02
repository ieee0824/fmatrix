package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"fmatrix/internal/benchpair"
	"fmatrix/internal/single"
)

// Warm up independently of matrix performance. Do not inspect, discard,
// or repeat a measured pair. The standard load test still follows this
// step even when the warmup reaches its cap.
func warmReference(name string, seed uint64, w io.Writer, probe func(time.Duration) (int, [32]time.Duration)) {
	consecutive := 0
	for step := range 16 {
		reps, v := probe(20 * time.Millisecond)
		for i, x := range v {
			if _, err := fmt.Fprintf(w, "%d,%s,%d,%d,%d,%d\n", seed, name, step, i, reps, x.Nanoseconds()); err != nil {
				panic(err)
			}
		}
		slices.Sort(v[:])
		if v[3] > 0 && 10*v[28] <= 11*v[3] {
			consecutive++
		} else {
			consecutive = 0
		}
		if consecutive == 2 {
			return
		}
	}
}

func runSettled(cmd *benchpair.Command, path string, jobs []benchpair.Job, anchor string) {
	if path != "" {
		if cmd.Audit || cmd.Smoke || cmd.Case != "" || cmd.Width >= 0 || cmd.Health == "" || path == cmd.Health {
			panic("use -settle with a complete -scatter, -confirm, -word, -parity, -energy, -carry, -chain, -stripe, -peak, -geometry, -margin, -lanes, -quartet, -envelope, -bands, -middle, -slab, -scaled, -nines, -adjacent, -fifth, -duet, -powers, -octets, -ladders, -twist, -couple, -joined, -room, -norms, -waves, -prefix, -sidon, -sixsum, -recenter, -weave or -tall run and -health")
		}
		out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			panic(err)
		}
		defer func() {
			if err := out.Close(); err != nil {
				panic(err)
			}
		}()
		if _, err = fmt.Fprintln(out, "series,case,step,index,reps,wall_ns"); err != nil {
			panic(err)
		}
		for j, job := range jobs {
			jobs[j].Methods = func() []single.Method {
				methods := job.Methods()
				warmReference(job.Name, cmd.Seed, out, single.ReferenceWindow)
				return methods
			}
		}
	}
	cmd.Execute(jobs, anchor)
}
