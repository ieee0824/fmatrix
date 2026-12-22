package main

import (
	fm "fmatrix"
	"math"
	"math/rand/v2"
	"testing"
)

func TestProjectionClient(t *testing.T) {
	const m, k = 96, 96
	rng := rand.New(rand.NewPCG(2519, 81))
	x := problem{make([]float32, m*k), make([]float32, k), m, k, 1, 64, 32}
	for i := range x.a {
		x.a[i] = rng.Float32()*2 - 1
	}
	clear(x.a[:k+32])
	for i := range x.b {
		x.b[i] = (rng.Float32() - .5) * 13
	}
	for i, desc := range projections {
		id := projectionCode(i)
		version := uint32(32)
		if id >= 116 {
			version = 43
		} else if id >= 111 {
			version = 41
		} else if id >= 105 {
			version = 39
		} else if id >= 103 {
			version = 38
		}
		if modes[desc.name] != id || minimumVersion(desc.name) != version {
			t.Fatal(desc)
		}
		if _, _, ok := x.chooseFor(desc.name, version-1); ok {
			t.Fatal("old client accepted", desc)
		}
		req, name, ok := x.chooseFor(desc.name, version)
		if !ok || name != desc.name || word(req, 0) != id {
			t.Fatal(desc)
		}
		p, ok := fm.PackProjection(x.a, m, k, desc.layout)
		if !ok || len(req) != 24+p.Bytes()+4*k {
			t.Fatal(desc)
		}
		y := make([]float32, m)
		if projectionA16(id) {
			if !p.MulVec16(y, x.b, make([]int16, k)) {
				t.Fatal(desc)
			}
		} else if !p.MulVec(y, x.b, make([]int8, k)) {
			t.Fatal(desc)
		}
		r := floats(words(0, 1, 0, 32), y)
		check, kind, err := verifyMode(r, x, id, nil)
		if err != nil || check.different == 0 || quantizedMode(id) != (kind == "go-integer-and-fp64") {
			t.Fatal(desc, kind, check, err)
		}
		if quantizedMode(id) {
			// Change a single, otherwise correctly computed element.
			y[4] = math.Nextafter32(y[4], 1)
			if _, err := verifyProjection(floats(words(0, 1, 0, 32), y), x, id); err == nil {
				t.Fatalf("missed 1 ulp in %s", name)
			}
		}
	}
	for _, automatic := range []string{"auto", "memory"} {
		if _, name, ok := x.chooseFor(automatic, 32); !ok || quantizedMode(modes[name]) {
			t.Fatal("lossy automatic selection", name)
		}
	}
	bad := problem{x.a[:k], x.b, 1, k, 1, 64, 32}
	if _, _, ok := bad.encode("w8-dual", 1); ok {
		t.Fatal("odd row count")
	}
}
