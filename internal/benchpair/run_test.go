package benchpair

import (
	"bytes"
	"encoding/csv"
	"fmatrix/internal/single"
	"io"
	"testing"
	"time"
)

func TestSmoke(t *testing.T) {
	defer single.Start()()
	f := func() {}
	jobs := []Job{{"x", "unit", 3, 4, 1, func() []single.Method {
		return []single.Method{{Name: "foo", Run: f, Cap: 10}, {Name: "bar", Run: f, Cap: 11}}
	}}}
	var buf bytes.Buffer
	Run(&buf, io.Discard, jobs, 9621, true)
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 9 || len(rows[0]) != 22 {
		t.Fatal(rows, err)
	}
	for i, row := range rows[1:] {
		if row[12] != "product" || row[15] != "x" || row[20] != "4" || row[4] != rows[1+4*(i/4)+3-i%4][4] {
			t.Fatal(row)
		}
	}
}

func TestSettledAndMatched(t *testing.T) {
	var d [32]time.Duration
	for i := range d {
		d[i] = 100
	}
	for i := range 3 {
		d[i] = 200
	}
	if !settled(d) {
		t.Fatal(d)
	}
	d[10] = 111
	if settled(d) {
		t.Fatal(d)
	}
	d[10] = 110
	if !settled(d) {
		t.Fatal(d)
	}
	defer single.Start()()
	var buf, ref bytes.Buffer
	RunMatched(&buf, io.Discard, &ref, []Job{{"u", "unit", 5, 5, 1, func() []single.Method {
		return []single.Method{{Name: "anchor", Run: func() {}, Cap: 1}}
	}}}, 10123, true, "anchor")
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil || len(rows) != 9 {
		t.Fatal(err, len(rows))
	}
	windows, err := csv.NewReader(&ref).ReadAll()
	if err != nil || len(windows) < 33 || (len(windows)-1)%32 != 0 || len(windows) > 129 {
		t.Fatal(err, len(windows))
	}
}
