package main

import "testing"

func TestBothScales(t *testing.T) {
	var a [batches][32]float64
	for i := range a {
		for j := range a[i] {
			a[i][j] = 100 + float64(j%2)*10
		}
	}
	if n, lo, hi, ok := check(a); !ok || n != 6 || lo != 100 || hi != 110 {
		t.Fatal(n, lo, hi, ok)
	}
	b := a
	for i := range 3 {
		for j := range b[i] {
			b[i][j] *= 2
		}
	}
	if n, _, _, ok := check(b); ok || n != 6 {
		t.Fatal("level shift", n)
	}
	for i := range 2 {
		for j := range 4 {
			a[i][j] = 120
		}
		if n, _, _, ok := check(a); n != 5-i || ok != (i == 0) {
			t.Fatal("within window", n, ok)
		}
	}
}
