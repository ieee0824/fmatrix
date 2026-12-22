package main

import (
	"math"
	"testing"
)

func TestOrderDiagnostic(t *testing.T) {
	const n = 4352
	a, b := make([]float32, n), make([]float32, n)
	for i := range n {
		a[i] = 1
		b[i] = 0x1p-25
	}
	b[0] = 1
	r := words(0, 1, 0, 35, math.Float32bits(1))
	check, fail, e := verifySequential(r, a, b, 1, n, 1)
	if e != nil || check.worst <= 2e-5 || fail != 1 || check.different != 1 {
		t.Fatal(check, fail, e)
	}
	if _, e := verifyAll(r, a, b, 1, n, 1); e == nil {
		t.Fatal("usual limit was bypassed")
	}
	r[16] ^= 1
	if _, _, e := verifySequential(r, a, b, 1, n, 1); e == nil {
		t.Fatal("ignored a one-bit error")
	}
}
