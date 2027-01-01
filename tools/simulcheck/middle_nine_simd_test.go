//go:build goexperiment.simd

package main

import (
	"fmatrix/internal/single"
	"testing"
)

// All 9 columns, shorter prefixes, and both tails and complete SIMD
// batches. Include simultaneous carries and a support failure.
func TestMiddleNineMatrix(t *testing.T) {
	if single.BLASSequence == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for trial, h := range []int{2, 9, 36, 144, 145, 288, 512, 576} {
		const k = 512
		n := 3 * h
		r := drawRows(rectCase{"nine", 4, k, n, uint64(511411 + trial)})
		for row := range 4 {
			for l := range k {
				r.a[row*k+l] = int8(1 - 2*(row%2))
			}
		}
		for j, b := range r.b {
			if j == 0 {
				continue
			}
			clear(b)
			for i := range h {
				count := []int{0, 180, 320, 512}[j]
				for l := range count {
					b[l*n+i] = 1
					b[l*n+i+h] = -1
				}
			}
		}
		r.reference()
		w, m := r.tripleWork(), r.supports()
		for j := range r.b {
			pair := axisFold(w.b[j], k, n)
			for _, aligned := range []bool{true, false} {
				p := r.middleAs(j, m, true, aligned)
				for mode := middleSmart; mode <= middleOne; mode++ {
					s := checkMiddleAnswer(t, r, w, p, j, mode, pair)
					if j == 3 && !s.fallback || j > 0 && j < 3 && (s.fallback || s.mismatch == 0) {
						t.Fatal(h, j, aligned, mode, s)
					}
				}
			}
		}
	}
}
