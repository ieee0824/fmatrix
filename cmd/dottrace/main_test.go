package main

import (
	"encoding/binary"
	"math"
	"testing"
)

func TestSmallTerms(t *testing.T) {
	const k = 4352
	a, b := make([]float32, k), make([]float32, k)
	for i := range k {
		a[i] = 1
		b[i] = 0x1p-25
	}
	b[0] = 1
	seq := dot(a, b, 1, k, 1, k)
	slab := dot(a, b, 1, k, 1, 64)
	if seq.fail != 1 || slab.fail != 0 || seq.bad != 0 || slab.bad != 0 || seq.worst <= slab.worst {
		t.Fatal(seq, slab)
	}
	if binary.LittleEndian.Uint32(seq.result) != math.Float32bits(1) {
		t.Fatal("rounding")
	}
}
func TestRangeDetect(t *testing.T) {
	v := dot([]float32{0x1p-120}, []float32{0x1p-120}, 1, 1, 1, 1)
	if v.bad == 0 {
		t.Fatal("underflow")
	}
}
