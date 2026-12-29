package main

import (
	"math/rand/v2"
	"testing"
)

func TestExpansion(t *testing.T) {
	for i := range 256 {
		r := generator(byte(i))
		var word uint64 = 1
		for k := 1; k <= 20; k++ {
			word *= uint64(i)
			if k >= 11 && r[k-11] != float64(int64(word)) {
				t.Fatal("power", i, k)
			}
		}
		var f scores
		addGenerated(&f, byte(i), 1)
		if r != f {
			t.Fatal("on demand", i)
		}
	}
	if encode(make([]byte, pixels)) != (input{}) {
		t.Fatal("blank image")
	}
}

func TestProducts(t *testing.T) {
	gen := rand.New(rand.NewPCG(753, 612))
	for q := 1; q <= features; q++ {
		var b alphabet
		var x input
		for i := range b {
			b[i] = byte(i % q)
			x[i] = float32(gen.NormFloat64())
		}
		d := expand(&b)
		p := compile(&b)
		if len(p.code) != q || p.indexed(&x) != d.dot(&x) || b.streamed(&x) != d.dot(&x) || p.grouped(&x) != p.compact(&x) {
			t.Fatal(q)
		}
		if testing.AllocsPerRun(4, func() {
			_ = p.grouped(&x)
			_ = p.indexed(&x)
			_ = b.streamed(&x)
			_ = p.compact(&x)
			_ = d.dot(&x)
		}) != 0 {
			t.Fatal("per-image allocation")
		}
	}
}
