package main

import (
	"bytes"
	"encoding/csv"
	"fmatrix/internal/single"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestStream(t *testing.T) {
	for _, name := range []string{"step:8", "mix1:25x29x1", "walk:29x17x3", "diagonal:19x33x9"} {
		p := generate(name, 481)
		names := strings.Split("go,one,state,one-checked,state-checked,spmm,prepare-one,prepare-state,one-total,one-total-checked,state-total,state-total-checked", ",")
		ms, n := p.stream(names, 5)
		if len(ms) != len(names) || n != p.k*p.n*5*4 {
			t.Fatal("wrong pool", name)
		}
		for _, m := range ms {
			if m.Name != "go" && m.grid != "true" || m.retained < m.bytes {
				t.Fatal("missing proof or retained bytes", m.Name)
			}
		}
	}
}

func TestCycles(t *testing.T) {
	defer single.Start()()
	var w bytes.Buffer
	names := "go,one,prepare-one,state"
	if single.BLASSequence != nil {
		names += ",blas,blas-call,gemv"
	}
	streamTrials(&w, "step:31x31x1", names, 577, 4, single.Schedule{Pairs: 1, Seed: 927, Target: time.Millisecond, Probe: time.Millisecond})
	rows, err := csv.NewReader(&w).ReadAll()
	if err != nil || len(rows) != 2*len(strings.Split(names, ","))+1 {
		t.Fatal(err, len(rows))
	}
	for _, row := range rows[1:] {
		r := map[string]string{}
		for j, k := range rows[0] {
			r[k] = row[j]
		}
		n, _ := strconv.Atoi(r["cycles"])
		count, _ := strconv.Atoi(r["reps"])
		if r["method"] != "prepare-one" {
			n *= 4
		}
		if n != count || n <= 0 {
			t.Fatal("wrong count")
		}
	}
}
