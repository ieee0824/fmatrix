package main

import (
	"bytes"
	"encoding/csv"
	"io"
	"testing"
)

func TestFrontierCSV(t *testing.T) {
	var buf bytes.Buffer
	if err := run(&buf, 16, true); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 31 {
		t.Fatalf("got %d rows", len(rows))
	}
	records := make(map[string][]string)
	for _, row := range rows[1:] {
		if row[1] != "16" {
			t.Fatal(row)
		}
		records[row[0]+"/"+row[2]] = row
	}
	for name, expected := range map[string]string{
		"signed/full": "1808", "signed/cut": "1796", "signed/physical": "1232",
		"drift/cut": "1824", "drift/delta-cut": "2304", "drift/shift-cut": "2769",
		"drift/delta-center": "3587", "drift/delta-shift": "2556",
		"distinct/full": "7936", "distinct/physical": "7936",
	} {
		if r := records[name]; r == nil || r[3] != expected {
			t.Fatalf("%s: want selected %s, got %v", name, expected, r)
		}
	}
	if records["signed/physical"][7] != "2352" || records["drift/delta-shift"][7] != "2654" {
		t.Fatal("physical transfer count")
	}
	if records["repeated/values"][7] == records["repeated/inputs"][7] {
		t.Fatal("expected semantic grouping to remove transfers")
	}
	if err := run(io.Discard, 17, false); err == nil {
		t.Fatal("invalid maximum size accepted")
	}
}
