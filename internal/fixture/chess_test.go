package fixture

import (
	"strings"
	"testing"
)

func TestChessCoding(t *testing.T) {
	var src strings.Builder
	for i, s := range []string{"b", "n", "w"} {
		raw := strings.Split(strings.Repeat("f,", 35)+"n,ignored", ",")
		raw[12] = []string{"g", "l", "g"}[i]
		raw[14] = s
		if i == 1 {
			raw[35] = "t"
		}
		src.WriteString(strings.Join(raw, ",") + "\n")
	}
	a, b, err := parseChess(strings.NewReader(src.String()), 3, 36, 2)
	if err != nil || len(a) != 108 || len(b) != 72 {
		t.Fatal(err)
	}
	for i := range 3 {
		if a[i*36+14] != float32(i-1) || a[i*36+12] != float32(2*(i%2)-1) || a[i*36+35] != a[i*36+12] {
			t.Fatal(i)
		}
		if i < 2 {
			for l := range 36 {
				if a[i*36+l] != b[l*2+i] {
					t.Fatal(i, l)
				}
			}
		}
	}
	if _, _, err := parseChess(strings.NewReader("z"+src.String()[1:]), 1, 36, 1); err == nil {
		t.Fatal("invalid value")
	}
	if _, _, err := parseChess(strings.NewReader(src.String()), 1, 35, 1); err == nil {
		t.Fatal("invalid k")
	}
}
