package fixture

import (
	"math"
	"slices"
	"testing"
)

func TestGroup4(t *testing.T) {
	w := []float32{7, 2.5, 3.5, -4.5, 0, 0, 1, -14, 3, 0, -0.5, -1}
	a, s, e := Group4(w, 2, 6, 4)
	if e != nil || !slices.Equal(s, []float32{1, 0, 2, 1.0 / 7}) {
		t.Fatal("scales", s, e)
	}
	if !slices.Equal(a, []int8{7, 2, 4, -4, 0, 0, 0, -7, 2, 0, -3, -7}) {
		t.Fatal("codes", a)
	}
	for _, v := range []float32{float32(math.Inf(1)), float32(math.NaN()), math.SmallestNonzeroFloat32} {
		if _, _, err := Group4([]float32{v}, 1, 1, 1); err == nil {
			t.Fatal("accepted", v)
		}
	}
	if _, _, err := Group4(w, 2, 6, 0); err == nil {
		t.Fatal("group zero")
	}
	if _, err := WeightSample("../outside", 1280); err == nil {
		t.Fatal("unknown label")
	}
}
