//go:build darwin && cgo && accelerate

package main

import (
	"bytes"
	"math"
	"testing"
)

func TestExactDoubleReference(t *testing.T) {
	const m, k, n = 259, 139, 57
	x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
	for i := range x.a {
		x.a[i] = float32(i%127 - 63)
	}
	for i := range x.b {
		x.b[i] = float32(i%41 - 20)
	}
	r := make([]byte, 16+4*m*n)
	for i := range m {
		for j := range n {
			sum := 0
			for l := range k {
				sum += int(x.a[i*k+l]) * int(x.b[l*n+j])
			}
			le.PutUint32(r[16+4*(i*n+j):], math.Float32bits(float32(sum)))
		}
	}
	if !verifyByteProduct(r, x) {
		t.Fatal("independent product did not match")
	}
	original := floats(nil, x.a)
	file := x
	file.a = nil
	if !verifyByteBands(r, file, newCheckBand(file, bytes.NewReader(original))) {
		t.Fatal("reader reference")
	}
	le.PutUint32(original[len(original)-4:], math.Float32bits(251))
	if verifyByteBands(r, file, newCheckBand(file, bytes.NewReader(original))) {
		t.Fatal("reference ignored final row")
	}
	r[len(r)-4] ^= 1
	if verifyByteProduct(r, x) {
		t.Fatal("last element was not checked")
	}
	r[len(r)-4] ^= 1
	for _, bad := range []float32{.5, 256, -256, float32(math.NaN()), float32(math.Inf(1))} {
		x.a[0] = bad
		if verifyByteProduct(r, x) {
			t.Fatal(bad)
		}
	}
}

func TestLargeFileExactDispatch(t *testing.T) {
	const m, k, n = 1024, 1024, 256
	x := problem{make([]float32, m*k), make([]float32, k*n), m, k, n, 64, 32}
	for i := range x.a {
		x.a[i] = 1
	}
	for i := range x.b {
		x.b[i] = -2
	}
	r := make([]byte, 16+4*m*n)
	for i := range m * n {
		le.PutUint32(r[16+4*i:], math.Float32bits(-2*k))
	}
	if v, which, err := verifyFileProduct(r, x); err != nil || v != (comparison{}) || which != "accelerate-fp64-exact" {
		t.Fatal(v, which, err)
	}
	// A discrepancy at the first position must reach the ordinary
	// diagnostic, even if the preceding optimized check was successful.
	le.PutUint32(r[16:], math.Float32bits(-1))
	if _, which, err := verifyFileProduct(r, x); err == nil || which != "go-fp64" {
		t.Fatal(which, err)
	}
}
