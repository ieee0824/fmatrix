package fmatrix

import (
	"encoding/binary"
	"fmt"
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

func TestPiDictionaryWire(t *testing.T) {
	const m = 128
	const k = 128
	x := make([]float32, m*k)
	for i := range m {
		for j := range k {
			x[i*k+j] = []float32{-.5, 1, 2, -4}[i%4] * float32(1+((i%7+j)%11))
		}
	}
	d := Compress(x, m, k, 32)
	raw, ok := d.AppendPi(nil)
	if !ok || d.Groups() != 1 {
		t.Fatal("expected single joined group")
	}
	get := func(j int) uint32 { return binary.LittleEndian.Uint32(raw[j*4:]) }
	nr := int(get(1))
	if int(get(0)) != k || nr != 7 {
		t.Fatal(nr)
	}
	for i := range m {
		id := get(2 + nr*k + i)
		for j := range k {
			got := math.Float32frombits(id&0xffff0000) * math.Float32frombits(get(2+int(id&65535)*k+j))
			if got != x[i*k+j] {
				t.Fatal("descriptor did not reconstruct A")
			}
		}
	}
}

func TestWideAndConcurrent(t *testing.T) {
	m, k, n := 101, 131, 1024
	rng := rand.New(rand.NewPCG(76, 43))
	a, b, c := make([]float32, m*k), make([]float32, k*n), make([]float32, m*n)
	for i := range a {
		a[i] = float32((i%k+i/k%5)%11 - 5)
	}
	for i := range b {
		b[i] = float32(rng.IntN(9) - 4)
	}
	Blocked(c, a, b, m, k, n)
	d := Compress(a, m, k, 32)
	for i := 0; i < 5; i++ {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			t.Parallel()
			got := make([]float32, len(c))
			if i == 0 {
				Mul(got, a, b, m, k, n)
			} else {
				d.Mul(got, b, n)
			}
			if !slices.Equal(c, got) {
				t.Fatal("wrong product")
			}
		})
	}
}
