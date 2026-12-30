package benchpair

import (
	"encoding/csv"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"

	"fmatrix/internal/single"
)

// Command holds the common controls for an isolated matched study.
// A partial run is useful for debugging but never a substitute for
// a complete series when checking the result archive.
type Command struct {
	Seed         uint64
	Health, Case string
	Width        int
	Audit, Smoke bool
}

func Register(fs *flag.FlagSet, seed uint64) *Command {
	c := new(Command)
	fs.Uint64Var(&c.Seed, "series", seed, "job and balanced-order seed (does not change inputs)")
	fs.StringVar(&c.Health, "health", "", "new file for all independent reference windows")
	fs.BoolVar(&c.Audit, "audit", false, "construct, validate and list every method without timing")
	fs.BoolVar(&c.Smoke, "smoke", false, "short schedule for at most two jobs")
	fs.StringVar(&c.Case, "case", "", "restrict to one named matrix")
	fs.IntVar(&c.Width, "width", -1, "restrict to one right width, or 0 for setup")
	return c
}

func (c *Command) selectJobs(jobs []Job) []Job {
	if c.Width < -1 || c.Seed == 0 || c.Audit && (c.Smoke || c.Health != "") {
		panic("invalid schedule options")
	}
	used := map[string]map[int]bool{}
	var out []Job
	for _, j := range jobs {
		if c.Case != "" && j.Name != c.Case || c.Width >= 0 && j.N != c.Width {
			continue
		}
		if j.Name == "" || j.Group == "" || j.M <= 0 || j.K <= 0 || j.N < 0 || j.Methods == nil || used[j.Name][j.N] {
			panic("bad job: " + j.Name)
		}
		if used[j.Name] == nil {
			used[j.Name] = map[int]bool{}
		}
		used[j.Name][j.N] = true
		out = append(out, j)
	}
	if len(out) == 0 {
		panic("no matching job")
	}
	return out
}

func audit(out, log io.Writer, jobs []Job, anchor string) {
	w := csv.NewWriter(out)
	row := func(v ...string) {
		if e := w.Write(v); e != nil {
			panic(e)
		}
	}
	row("case", "group", "m", "k", "n", "method", "batch", "cap")
	it := strconv.Itoa
	for i, j := range jobs {
		fmt.Fprintln(log, i+1, "/", len(jobs), "audit", j.Name, j.N)
		seen := map[string]bool{}
		for _, m := range j.Methods() {
			if m.Name == "" || m.Name == "duplicate" || m.Cap < 0 || seen[m.Name] || m.Run == nil {
				panic("invalid method")
			}
			seen[m.Name] = true
			// Product constructors verify all four inputs against an
			// independent oracle. Also exercise each actual driver once.
			if m.Setup != nil {
				m.Setup()
			}
			if m.Batch != nil {
				m.Batch(1)
			} else {
				m.Run()
			}
			row(j.Name, j.Group, it(j.M), it(j.K), it(j.N), m.Name, strconv.FormatBool(m.Batch != nil), it(m.Cap))
		}
		if !seen[anchor] {
			panic("missing matched method: " + anchor)
		}
		w.Flush()
		if e := w.Error(); e != nil {
			panic(e)
		}
	}
}

// Execute locks the calling goroutine to one OS thread. It also
// requests single-threaded Accelerate when compiled with that tag.
func (c *Command) Execute(jobs []Job, anchor string) {
	jobs = c.selectJobs(jobs)
	defer single.Start()()
	if c.Audit {
		audit(os.Stdout, os.Stderr, jobs, anchor)
		return
	}
	if c.Health == "" {
		panic("a new -health file is required when timing")
	}
	f, err := os.OpenFile(c.Health, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
	if err != nil {
		panic(err)
	}
	defer func() {
		if err := f.Close(); err != nil {
			panic(err)
		}
	}()
	RunMatched(os.Stdout, os.Stderr, f, jobs, c.Seed, c.Smoke, anchor)
}
