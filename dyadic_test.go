package fmatrix

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestAdaptiveRecords(t *testing.T) {
	rng := rand.New(rand.NewPCG(832, 511))
	modes := map[byte]int{}
	for z := 0; z < 8000; z++ {
		n := 1 + rng.IntN(64)
		exp := rng.IntN(255) - 127
		width := []uint{7, 15, 23, 24}[z%4]
		p := make([]float32, n)
		for j := range p {
			code := rng.IntN(2<<width) - 1<<width
			p[j] = float32(math.Ldexp(float64(code), exp))
		}
		switch z % 11 {
		case 0:
			p[0] = math.Float32frombits(rng.Uint32())
		case 1:
			p[n-1] = math.Float32frombits(0x80000000)
		case 2:
			p[0] = 0
		case 3:
			p[0] = math.Float32frombits(1)
		case 4:
			for j := range p {
				p[j] = rng.Float32()*2 - 1
			}
		}
		size := adaptiveRecord(nil, 0, p)
		if size > encodeRecord(nil, 0, p) {
			t.Fatal("record grew")
		}
		data := make([]byte, size)
		if adaptiveRecord(data, 0, p) != size {
			t.Fatal(size)
		}
		modes[data[0]]++
		out := make([]float32, n)
		if decodePanel(out, data, 0) != size {
			t.Fatal("length")
		}
		for j, v := range p {
			if math.Float32bits(out[j]) != math.Float32bits(v) {
				t.Fatalf("record %d, width %d, item %d, %x vs %x", z, data[0], j, math.Float32bits(v), math.Float32bits(out[j]))
			}
		}
	}
	for _, mode := range []byte{34, 35, 36} {
		if modes[mode] == 0 {
			t.Fatal(modes)
		}
	}
}
func TestFixedPointEndpoints(t *testing.T) {
	for _, bytes := range []int{1, 2, 3} {
		low := -float32(int32(1) << (8*bytes - 1))
		x := []float32{low, -low - 1, 1}
		s, e := fixedPoint(x)
		if s != bytes || e != 0 {
			t.Fatal(x, s, e)
		}
		x[1] = -low
		if size, _ := fixedPoint(x); size == bytes {
			t.Fatal("positive endpoint overflow")
		}
	}
}
func TestAdaptiveMultiply(t *testing.T) {
	for _, d := range [][3]int{{1, 1, 1}, {17, 65, 9}, {64, 64, 64}, {19, 129, 33}} {
		m, k, n := d[0], d[1], d[2]
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := range a {
			a[i] = float32(i%239-121) / 1024
		}
		for i := range b {
			b[i] = float32((i*3791)%1024-511) / 16384
		}
		var w Workspace
		c, ref := make([]float32, m*n), make([]float32, m*n)
		w.MulCompact(c, PackLeftAdaptive(a, m, k), PackRightAdaptive(b, k, n))
		w.Mul(ref, a, b, m, k, n)
		for i := range c {
			if c[i] != ref[i] {
				t.Fatal(i)
			}
		}
	}
}
