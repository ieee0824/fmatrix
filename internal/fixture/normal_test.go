package fixture

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestNormal(t *testing.T) {
	a, b := Normal(23, 29, 31, rand.New(rand.NewPCG(1309, 17)))
	if len(a) != 23*29 || len(b) != 29*31 {
		t.Fatal(len(a), len(b))
	}
	check := rand.New(rand.NewPCG(1309, 17))
	for _, side := range [][]float32{a, b} {
		off := 0
		for _, value := range side {
			if value != float32(check.NormFloat64()) {
				t.Fatal("normal samples must be contiguous")
			}
			x := float64(value) * (1 << 23)
			if x != math.Trunc(x) {
				off++
			}
		}
		if off < len(side)/5 {
			t.Fatalf("only %d of %d values off the fixed grid", off, len(side))
		}
	}
}
