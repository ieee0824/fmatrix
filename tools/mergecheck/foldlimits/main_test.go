package main

import (
	"bytes"
	"encoding/csv"
	"io"
	"strconv"
	"strings"
	"testing"
)

func records(t *testing.T, suite string) [][]string {
	t.Helper()
	var buf bytes.Buffer
	if err := run(&buf, suite, 4); err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

func TestAllTrees(t *testing.T) {
	rows := records(t, "trees")
	if len(rows) != 5 {
		t.Fatal(rows)
	}
	for i, want := range []string{"6336", "10608", "6648", "1080"} {
		row := rows[i+1]
		if row[0] != strconv.Itoa(i-2) || row[1] != want || row[2] != "15" || row[3] != "3" {
			t.Fatal(row)
		}
	}
	seen := make(map[string]bool)
	for _, row := range records(t, "witness")[1:] {
		if seen[row[1]] || row[6] != "-2" || row[7] != "-1" || row[0] == "folded" && row[5] != "7" {
			t.Fatal(row)
		}
		seen[row[1]] = true
	}
	if len(seen) != 18 {
		t.Fatal(seen)
	}
}

func TestExamples(t *testing.T) {
	// Each entry is the sum over the entire right operand. The selected
	// method pays 16 sign reversals per vector for the two scans.
	want := map[string]string{
		"torus/0/raw": "5872", "torus/1/raw": "5872",
		"torus/0/first": "3896", "torus/1/first": "3895",
		"torus/0/last": "3803", "torus/1/last": "3802",
		"torus/0/selected": "3704", "torus/1/selected": "3704",
		"torus/0/corrected": "768", "torus/1/corrected": "816",
		"copies/0/raw": "140", "copies/1/raw": "140",
		"copies/0/first": "8", "copies/1/first": "11",
		"copies/0/direct": "8", "copies/1/direct": "11",
	}
	rows := records(t, "examples")
	if len(rows) != 23 {
		t.Fatalf("got %d records", len(rows))
	}
	for _, row := range rows[1:] {
		key := row[0] + "/" + row[2] + "/" + row[11]
		if v, ok := want[key]; ok {
			if row[17] != v {
				t.Fatalf("%s has %s operations, want %s", key, row[17], v)
			}
			delete(want, key)
		}
		if row[3] != row[6] || row[2] == "1" && row[8] != row[9] || row[2] == "0" && row[9] != "0" {
			t.Fatal(row)
		}
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestCladeAndRejections(t *testing.T) {
	rows := records(t, "clade")
	for i, want := range []string{"0,8,393216,358624,34592", "1,4,65536,65136,400", "2,2,32768,32632,136"} {
		if strings.Join(rows[i+1], ",") != want {
			t.Fatal(rows[i+1])
		}
	}
	if err := run(io.Discard, "other", 4); err == nil {
		t.Fatal("accepted unknown suite")
	}
	if err := run(io.Discard, "examples", 5); err == nil {
		t.Fatal("accepted unsupported side")
	}
	for _, a := range []columns{{{1}, {1}, {1}, {1}}, {{1}, {1}, {1}, {4}}} {
		if _, err := relations(a); err == nil {
			t.Fatal("accepted ambiguous or missing relation")
		}
	}
}

func TestFourLeafTree(t *testing.T) {
	a := columns{{1, 1}, {1, 2}, {2, 1}, {1, 1}}
	x := columns{{1, -1, -2, 2}}
	c, err := balanced(a, x, columns{{-2, -1}}, "witness")
	if err != nil {
		t.Fatal(err)
	}
	if c[0].products != 2 || c[0].adds != 4 || c[0].cancelled != 2 || c[0].edges != 10 {
		t.Fatal(c)
	}
}
