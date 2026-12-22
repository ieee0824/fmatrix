package fixture

import (
	"slices"
	"strings"
	"testing"
)

func TestWindows(t *testing.T) {
	const events = "1 3 1\n2 2 2\n3 1 2\n1 2 3\n1 3 4\n3 1 4\n"
	w, err := parseWindows(strings.NewReader(events), 3, 3, 3, 3, 6)
	if err != nil || !slices.Equal(w.Earlier, []int{0, 1, 2}) || !slices.Equal(w.Later, []int{0, 0, 2}) {
		t.Fatal(w, err)
	}
	a, b := w.Matrices()
	c := make([]float32, 9)
	w.Count(c)
	if !slices.Equal(c, []float32{1, 2, 2, 1, 2, 2, 1, 2, 3}) {
		t.Fatal(c)
	}
	for i, v := range c {
		var d float32
		for j := range 3 {
			d += a[i/3*3+j] * b[j*3+i%3]
		}
		if d != v {
			t.Fatal(i, d, v)
		}
	}
	if _, err := parseWindows(strings.NewReader(events), 2, 3, 2, 2, 6); err == nil {
		t.Fatal("accepted tied cut")
	}
	if _, err := parseWindows(strings.NewReader(events), 2, 3, 2, 3, 5); err == nil {
		t.Fatal("accepted surplus")
	}
}
