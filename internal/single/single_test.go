package single

import (
	"bytes"
	"encoding/csv"
	"runtime"
	"testing"
	"time"
)

func TestOrderAndOutput(t *testing.T) {
	old := runtime.GOMAXPROCS(0)
	done := Start()
	var methods []Method
	k := 0
	for _, s := range []string{"a", "b", "c", "d", "e"} {
		methods = append(methods, Method{Name: s, Run: func() { k++ }, Cap: 1})
	}
	var samples []Sample
	var out bytes.Buffer
	w := NewOutput(&out, "extra")
	Schedule{Pairs: 3, Target: 20 * time.Microsecond, Seed: 17, Probe: 200 * time.Microsecond}.Run(methods, func(x Sample) { samples = append(samples, x); w.Add(x, "my,data") })
	w.Flush()
	done()
	if runtime.GOMAXPROCS(0) != old || len(samples) != 30 {
		t.Fatal("incomplete experiment")
	}
	for i, v := range samples {
		pair := i / 10
		if v.Pair != pair || v.Pass != i/5%2 || v.Position != i%5 || v.Method != samples[pair*10+9-i%10].Method || v.Reps != 1 || v.Before <= 0 || v.After <= 0 {
			t.Fatal(i, v)
		}
	}
	rows, err := csv.NewReader(&out).ReadAll()
	if err != nil || len(rows) != 31 || rows[3][12] != "my,data" || k < 30 {
		t.Fatal("CSV", err, k)
	}
}

func TestBatchCountsAndThread(t *testing.T) {
	defer Start()()
	calls, singles := 0, 0
	f := Method{Name: "batch", Run: func() { singles++ }, Batch: func(n int) { calls += n }, Cap: 1}
	Schedule{Pairs: 2, Target: time.Millisecond, Seed: 100}.Run([]Method{f}, func(x Sample) {
		if x.Thread < 0 || x.Reps != 1 {
			t.Fatal(x)
		}
	})
	if calls != 5 || singles != 1 {
		t.Fatal(calls, singles)
	}
}

func TestMatchedSchedule(t *testing.T) {
	defer Start()()
	var events []Sample
	calls := 0
	anchor := Method{Name: "candidate", Cap: 1, Run: func() { calls++ }}
	Schedule{Pairs: 3, Target: time.Millisecond, Seed: 451, Probe: 100 * time.Microsecond}.RunMatched(
		[]Method{anchor, {Name: "other", Run: func() {}, Cap: 1}}, "candidate", func(s Sample) { events = append(events, s) })
	// One warm-up and one calibration call, then two labels in six passes.
	if calls != 14 || len(events) != 18 {
		t.Fatal(calls, len(events))
	}
	for _, s := range events {
		if s.Reps != 1 {
			t.Fatal(s)
		}
	}
	x, probe := ReferenceWindow(100 * time.Microsecond)
	if x <= 0 {
		t.Fatal("calibration")
	}
	for _, v := range probe {
		if v <= 0 {
			t.Fatal(v)
		}
	}
}
