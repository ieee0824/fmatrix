package benchpair

import (
	"bytes"
	"encoding/csv"
	"fmatrix/internal/single"
	"io"
	"testing"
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
