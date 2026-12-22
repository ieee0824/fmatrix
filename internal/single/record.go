package single

import (
	"encoding/csv"
	"fmt"
	"io"
	"strconv"
	"time"
)

// Output writes identical timing fields for all single-thread experiments.
// Extra columns describe the problem and the method for each sample.
type Output struct {
	csv     *csv.Writer
	columns int
}

func NewOutput(w io.Writer, extra ...string) *Output {
	h := []string{"start", "pair", "pass", "position", "method", "reps", "wall_ns", "cpu_ns", "probe_reps", "pre_ns", "post_ns", "thread_ns"}
	out := &Output{csv.NewWriter(w), len(extra)}
	if err := out.csv.Write(append(h, extra...)); err != nil {
		panic(err)
	}
	return out
}

func (o *Output) Add(s Sample, extra ...any) {
	if len(extra) != o.columns {
		panic("wrong number of observation fields")
	}
	row := []string{s.Start.UTC().Format(time.RFC3339Nano), strconv.Itoa(s.Pair), strconv.Itoa(s.Pass), strconv.Itoa(s.Position), s.Method, strconv.Itoa(s.Reps),
		strconv.FormatInt(s.Wall.Nanoseconds(), 10), strconv.FormatInt(s.CPU.Nanoseconds(), 10), strconv.Itoa(s.ProbeReps), strconv.FormatInt(s.Before.Nanoseconds(), 10), strconv.FormatInt(s.After.Nanoseconds(), 10), strconv.FormatInt(s.Thread.Nanoseconds(), 10)}
	for _, v := range extra {
		row = append(row, fmt.Sprint(v))
	}
	if err := o.csv.Write(row); err != nil {
		panic(err)
	}
}

func (o *Output) Flush() {
	o.csv.Flush()
	if err := o.csv.Error(); err != nil {
		panic(err)
	}
}
