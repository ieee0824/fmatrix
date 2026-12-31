//go:build goexperiment.simd

package main

import "testing"

func TestWidePairDomain(t *testing.T) {
	d := widePair
	lo, hi := make([]float32, 2*d.low+1), make([]float32, 2*d.low+1)
	for h := -d.high; h <= d.high; h++ {
		for i := range hi {
			hi[i] = float32(h*d.base + i - d.low)
		}
		splitWide2(lo, hi, float32(d.base))
		for i := range hi {
			if lo[i] != float32(i-d.low) || hi[i] != float32(h) {
				t.Fatal(d, h, i, lo[i], hi[i])
			}
		}
	}
}

func TestWideTripleDomain(t *testing.T) {
	for _, d := range wideTriples {
		width := 2*d.low + 1
		l, m, h := make([]float32, width*width), make([]float32, width*width), make([]float32, width*width)
		for high := -d.high; high <= d.high; high++ {
			for i := range h {
				h[i] = float32(i%width - d.low + d.base*(i/width-d.low+d.base*high))
			}
			splitWide3(l, m, h, float32(d.base))
			for i := range h {
				if l[i] != float32(i%width-d.low) || m[i] != float32(i/width-d.low) || h[i] != float32(high) {
					t.Fatal(d, high, i, l[i], m[i], h[i])
				}
			}
		}
	}
}
