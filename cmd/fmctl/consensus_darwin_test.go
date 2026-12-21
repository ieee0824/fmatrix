package main

import (
	"bytes"
	matrixinput "fmatrix/internal/fixture"
	"io"
	"math"
	"math/rand/v2"
	"testing"
)

func TestConsensusBand(t *testing.T) {
	const m, k, n = 131, 1088, 21
	a, b := matrixinput.Diagonal(m, k, n, rand.New(rand.NewPCG(2031, 33)))
	r := bytes.NewReader(floats(nil, a))
	for _, v := range []uint32{27, 28, 29, 30} {
		x := problem{a, b, m, k, n, 64, 32}
		codec, copyA, _, err := readBand(r, m, k, "consensus", v)
		if err != nil || copyA != nil {
			t.Fatal(err, "retained original")
		}
		req, method, ok := x.chooseFor("consensus", v)
		x.a = nil
		raw, name, valid := codec.encode(x)
		if !ok || !valid || !bytes.Equal(raw, req) || name != method || (v >= 29) != (name == "patch8-combined") ||
			minimumVersion(name) > v || x.describe(raw, name).Input != 4*k*(m+n) {
			t.Fatal(v, method, name)
		}
		left, err := leftOf(req, 42)
		if err != nil || left.end-24 != codec.patch.Bytes() {
			t.Fatal(left, err)
		}
	}
	if _, _, _, err := readBand(bytes.NewReader([]byte{1, 2}), m, k, "consensus", 29); err == nil {
		t.Fatal("truncation")
	}
	if _, _, ok := (problem{a, b, m, k, n, 64, 32}).chooseFor("consensus", 26); ok {
		t.Fatal("old app")
	}
}

func TestOriginalRows(t *testing.T) {
	const m, k, n = 259, 129, 9
	a, b := matrixinput.Diagonal(m, k, n, rand.New(rand.NewPCG(61, 7)))
	reply := make([]byte, 16+4*m*n)
	for i := range m {
		for j := range n {
			var z int
			for u := range k {
				z += int(a[i*k+u]) * int(b[u*n+j])
			}
			le.PutUint32(reply[16+4*(i*n+j):], math.Float32bits(float32(z)))
		}
	}
	x := problem{nil, b, m, k, n, 64, 32}
	raw := floats(nil, a)
	check := func(src io.ReaderAt) error {
		v, which, err := verifyOriginal(reply, x, src)
		if err == nil && (v != (comparison{}) || which != "go-fp64") {
			t.Fatal(v, which)
		}
		return err
	}
	if err := check(bytes.NewReader(raw)); err != nil {
		t.Fatal(err)
	}
	if check(nil) == nil || check(bytes.NewReader(raw[:len(raw)-1])) == nil {
		t.Fatal("accepted missing or truncated reference")
	}
	for _, v := range []float32{9999, float32(math.NaN()), math.SmallestNonzeroFloat32} {
		le.PutUint32(raw[len(raw)-4:], math.Float32bits(v))
		if check(bytes.NewReader(raw)) == nil {
			t.Fatal("changed last element missed", v)
		}
	}
}

func TestConsensusAutoWide(t *testing.T) {
	const m, k, n = 64, 64, 7
	a, b := make([]float32, m*k), make([]float32, k*n)
	for i := range m {
		for j := range k {
			a[i*k+j] = float32(2*(i%9)+1) * float32(2*(j%5)+1)
		}
	}
	x := problem{a, b, m, k, n, 64, 32}
	req, name, ok := x.chooseFor("consensus", 29)
	if !ok || name != "patch16-combined" || word(req, 0) != 54 {
		t.Fatal(ok, name)
	}
}
