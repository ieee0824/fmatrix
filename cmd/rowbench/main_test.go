package main

import (
	"bytes"
	"encoding/csv"
	"fmatrix/internal/single"
	"testing"
	"time"
)

func TestShapes(t *testing.T) {
	for _, spec := range []string{"step:1", "step:2x1x3", "step:7x33x17", "wide:8", "wide:9", "wide:11"} {
		s := parse(spec)
		p := s.plan()
		a, b := make([]float32, s.m*s.k), make([]float32, s.k*s.n)
		p.Unpack(a, b)
		y := make([]float64, s.m)
		row := make([]float32, s.n)
		for i := range s.m {
			var want float64
			for j := range s.n {
				var z float32
				for h := range s.k {
					z += a[i*s.k+h] * b[h*s.n+j]
				}
				if z != s.expected(i, j) {
					t.Fatal("formula does not match inputs")
				}
				row[j] = z
				want += float64(z) * float64(z)
			}
			exposure(y, "norm2")(i, row)
			if y[i] != want {
				t.Fatal("squared norm")
			}
			exposure(y, "edges")(i, row)
			if y[i] != float64(row[0])+float64(row[s.n-1]) {
				t.Fatal("edges")
			}
		}
	}
}

func TestCompare(t *testing.T) {
	defer single.Start()()
	buf := new(bytes.Buffer)
	out := single.NewOutput(buf, "case", "seed", "order_seed", "input_bytes", "scratch_bytes", "products", "live_rows", "consumer_bytes", "elements", "fp_exact")
	measure(out, "wide:65", []string{"norm2", "edges"}, "both", single.Schedule{Pairs: 2, Target: 50 * time.Microsecond, Probe: 100 * time.Microsecond})
	rec, err := csv.NewReader(buf).ReadAll()
	if err != nil || len(rec) != 17 {
		t.Fatal(err, len(rec))
	}
}
