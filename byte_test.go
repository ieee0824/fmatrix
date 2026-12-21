package fmatrix

import (
	"math"
	"slices"
	"testing"
)

func TestBytes(t *testing.T) {
	b := []float32{-128, 1, 127, 3, 4, 5}
	a := []float32{-1, 1, 2}
	raw, ok := AppendBytes(nil, a, b, 1, 3, 2)
	if !ok || !slices.Equal(raw, []byte{255, 1, 2, 0, 0, 0, 0, 0, 128, 127, 4, 0, 1, 3, 5, 0}) {
		t.Fatalf("interleaved words %v", raw)
	}
	for _, v := range []float32{128, -129, .5, math.Float32frombits(0x80000000), float32(math.Inf(1)), float32(math.NaN())} {
		a[0] = v
		if _, ok := AppendBytes(nil, a, b, 1, 3, 2); ok {
			t.Fatal("rounded", v)
		}
	}
}
