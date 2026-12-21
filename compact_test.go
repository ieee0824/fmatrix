package fmatrix

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func TestRecords(t *testing.T) {
	rng := rand.New(rand.NewPCG(14, 82))
	for rep := 0; rep < 5000; rep++ {
		x := make([]float32, 1+rng.IntN(64))
		for i := range x {
			switch rep % 5 {
			case 0:
				x[i] = math.Float32frombits(rng.Uint32())
			case 1:
				x[i] = math.Float32frombits(0x7fc00001)
			case 2:
				x[i] = float32(rng.IntN(255) - 127)
			case 3:
				x[i] = math.Float32frombits(rng.Uint32() & 0x80000000)
			case 4:
				x[i] = rng.Float32()*2 - 1
			}
		}
		data := make([]byte, encodeRecord(nil, 0, x))
		if encodeRecord(data, 0, x) != len(data) {
			t.Fatal("size")
		}
		y := make([]float32, len(x))
		if decodePanel(y, data, 0) != len(data) {
			t.Fatal("position")
		}
		for i := range x {
			if math.Float32bits(x[i]) != math.Float32bits(y[i]) {
				t.Fatalf("record %d item %d", rep, i)
			}
		}
	}
}
func TestWorkspace(t *testing.T) {
	var w Workspace
	if unsafe.Sizeof(w) != 6144 {
		t.Fatal("workspace budget")
	}
	rng := rand.New(rand.NewPCG(52, 7))
	for i := 0; i < 120; i++ {
		m, k, n := rng.IntN(50), rng.IntN(137), rng.IntN(55)
		x, y := make([]float32, m*k), make([]float32, k*n)
		for _, v := range [][]float32{x, y} {
			for j := range v {
				v[j] = float32(rng.IntN(23) - 11)
			}
		}
		a, b := PackLeft(x, m, k), PackRight(y, k, n)
		want, c := make([]float32, m*n), make([]float32, m*n)
		Blocked(want, x, y, m, k, n)
		w.Mul(c, x, y, m, k, n)
		if !slices.Equal(c, want) {
			t.Fatal("dense mismatch")
		}
		w.MulCompact(c, a, b)
		if !slices.Equal(c, want) {
			t.Fatalf("packed mismatch %d,%d,%d", m, k, n)
		}
		if i == 23 && testing.AllocsPerRun(10, func() { w.MulCompact(c, a, b) }) != 0 {
			t.Fatal("allocation in multiply")
		}
	}
}
