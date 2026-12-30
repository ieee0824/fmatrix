package benchpair

import (
	"bytes"
	"encoding/csv"
	"flag"
	"io"
	"math"
	"testing"

	"fmatrix/internal/single"
)

func expectPanic(t *testing.T, f func()) {
	t.Helper()
	defer func() {
		if recover() == nil {
			t.Fatal("expected rejection")
		}
	}()
	f()
}

func TestCommandJobs(t *testing.T) {
	fs := flag.NewFlagSet("unit", flag.ContinueOnError)
	c := Register(fs, 777)
	if err := fs.Parse([]string{"-audit", "-case", "x", "-width", "4"}); err != nil {
		t.Fatal(err)
	}
	calls := 0
	method := func() []single.Method { return []single.Method{{Name: "a", Run: func() { calls++ }}} }
	jobs := []Job{{"x", "synthetic", 8, 9, 1, method}, {"x", "synthetic", 8, 9, 4, method}, {"other", "synthetic", 8, 9, 4, method}}
	q := c.selectJobs(jobs)
	if len(q) != 1 || q[0].Name != "x" || q[0].N != 4 {
		t.Fatal(q)
	}
	var b bytes.Buffer
	audit(&b, io.Discard, q, "a")
	r, e := csv.NewReader(&b).ReadAll()
	if e != nil || len(r) != 2 || len(r[1]) != 8 || r[1][5] != "a" || calls != 1 {
		t.Fatal(r, e)
	}
	expectPanic(t, func() { c.selectJobs(append(jobs, jobs[1])) })
	expectPanic(t, func() { audit(io.Discard, io.Discard, q, "missing") })
	c.Width = 16
	expectPanic(t, func() { c.selectJobs(jobs) })
	c.Width = 1
	c.Smoke = true
	expectPanic(t, func() { c.selectJobs(jobs) })
}

func TestExactRange(t *testing.T) {
	if magnitude([]int64{0, 1, -2, math.MinInt64}) != 1<<63 ||
		!exact(1<<24, 1, 1, 24) || !exact(0, 1<<53, 1024, 53) ||
		exact(0, 1<<53+1, 1, 53) || exact(1, 1<<53, 2, 53) ||
		exact(1<<63, 1<<63, 64, 53) || !exact(33, 22, 1024, 24) {
		t.Fatal("range")
	}
}

func TestExactControls(t *testing.T) {
	defer single.Start()()
	a := []int64{1, -2, 0, 0, 0, 3}
	for _, n := range []int{1, 4} {
		var x, y [Changes][]int64
		for r := range x {
			b := make([]int64, 3*n)
			for i := range b {
				b[i] = int64(7*r - 2*i)
			}
			y[r] = make([]int64, 2*n)
			for i := range n {
				y[r][i] = b[i] - 2*b[n+i]
				y[r][n+i] = 3 * b[2*n+i]
			}
			x[r] = b
		}
		ms := AddExact(nil, a, x, y, 2, 3, n, true)
		loads := AddConversions(nil, a, 4, true)
		if len(ms) != len(loads) {
			t.Fatal("setup roster")
		}
		if single.DoubleSequence == nil {
			if len(ms) != 0 {
				t.Fatal("unexpected BLAS")
			}
			continue
		}
		if len(ms) != 2 || ms[0].Name != "blas" || ms[1].Name != "blas32" {
			t.Fatal(ms)
		}
		for j, m := range ms {
			m.Run()
			m.Batch(2)
			loads[j].Run()
		}
		if len(keep64) != len(a) || len(keep32) != len(a) {
			t.Fatal("conversion")
		}
		y[3][0]++
		expectPanic(t, func() { AddExact(nil, a, x, y, 2, 3, n, true) })
		expectPanic(t, func() { AddExact(nil, []int64{math.MinInt64, 0, 0, 0, 0, 0}, x, y, 2, 3, n, false) })
	}
}
