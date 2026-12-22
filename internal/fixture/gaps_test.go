package fixture

import (
	"slices"
	"strings"
	"testing"
)

func TestGaps(t *testing.T) {
	const events = "1 3 2\n2 2 7\n3 1 7\n1 3 8\n1 3 15\n1 3 15\n1 3 17\n1 3 20\n"
	g, err := readGaps(strings.NewReader(events), 3, 4, 3, 4, 8)
	if err != nil || !slices.Equal(g.Before, []int32{1, 0, 4}) || !slices.Equal(g.After, []int32{0, 2, 3}) {
		t.Fatal(g, err)
	}
	a, b := g.Matrices()
	c := make([]int64, 9)
	for i := range c {
		c[i] = 37
	}
	g.Cross(c)
	for i, v := range c {
		var total int64
		for t := range g.K {
			total += int64(a[i/3*g.K+t]) * int64(b[t*3+i%3])
		}
		if total != v {
			t.Fatal(i, total, v)
		}
	}
	if _, err := readGaps(strings.NewReader(events), 2, 4, 2, 5, 8); err == nil {
		t.Fatal("allowed a tied cut")
	}
	if _, err := readGaps(strings.NewReader(events), 4, 4, 2, 4, 8); err == nil {
		t.Fatal("missing preceding observation")
	}
	if _, err := readGaps(strings.NewReader(events), 2, 4, 2, 4, 7); err == nil {
		t.Fatal("trailing events")
	}
}
