//go:build goexperiment.simd

package main

import (
	"math/bits"
	"simd"
	"testing"

	"fmatrix/internal/single"
)

func TestRowOrder(t *testing.T) {
	for n := 1; n <= 5; n++ {
		for pattern := range 1 << (3 * n) {
			weights := make([]int, 3*n)
			for i := range weights {
				weights[i] = 127 + ((pattern >> i) & 1)
			}
			s, ok := rowOrder(weights, 127, true)
			_, fixed := rowOrder(weights, 127, false)
			needed := bits.OnesCount(uint(pattern & ((1 << (2 * n)) - 1)))
			if ok != (bits.OnesCount(uint(pattern)) <= n) || fixed != (needed == 0) {
				t.Fatal(n, pattern, ok, fixed)
			}
			if !ok {
				continue
			}
			if len(s) != needed {
				t.Fatal("non-minimal", n, pattern, s)
			}
			for _, p := range s {
				weights[p.low], weights[p.high] = weights[p.high], weights[p.low]
			}
			for _, w := range weights[:2*n] {
				if w > 127 {
					t.Fatal("unsorted", n, pattern, s)
				}
			}
		}
	}
}

func TestThreeReaders(t *testing.T) {
	// All direct results. The last chunk also exercises scalar cleanup.
	const width = 255
	a, b, c := make([]float32, width*width), make([]float32, width*width), make([]float32, width*width)
	for h := -255; h <= 255; h++ {
		for j := range c {
			c[j] = float32((j%width - 127) + (j/width-127)*256 + 65536*h)
		}
		if threeDirect(a, b, c) {
			t.Fatal(h)
		}
		for j := range c {
			if a[j] != float32(j%width-127) || b[j] != float32(j/width-127) || c[j] != float32(h) {
				t.Fatal(h, j)
			}
		}
	}
	for l := -191; l <= 191; l++ {
		for m := -191; m <= 191; m++ {
			z := l + 256*m
			if ((z+64*257)&(128*257) == 0) != (l >= -64 && l <= 63 && m >= -64 && m <= 63) {
				t.Fatal(l, m)
			}
		}
	}
	n := simd.Float32s{}.Len()*16 + 7
	a, b, c = a[:n], b[:n], c[:n]
	for i := range n {
		for _, x := range []int{-191, -128, -65, -64, -1, 0, 63, 64, 128, 191} {
			for _, w := range []int{1, 256} {
				for j := range c {
					c[j] = float32((j%511 - 255) * 65536)
				}
				c[i] += float32(w * x)
				mark := threeChecked(a, b, c)
				if mark != (x < -64 || x > 63) {
					t.Fatal(i, x, w, mark)
				}
				if !mark && (int(a[i])+int(b[i])*256 != x*w || c[i] != float32(i%511-255)) {
					t.Fatal(i, x, w)
				}
			}
		}
	}
}

func TestTripleEdges(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, m := range []int{1, 2, 3, 4, 7, 8, 17, 96} {
		r := drawRows(rectCase{"edge", m, 277, 11, 3})
		for _, w := range []int{127, 160, 191, 192, 255, 256} {
			clear(r.a)
			// One long row can always be moved to the top digit,
			// even if it must displace a padded zero.
			for j := range w {
				r.a[j] = 1
			}
			for i, b := range r.b {
				for j := range b {
					b[j] = 1 - 2*int8((j%r.n+i)%2)
				}
			}
			r.reference()
			makeTriple(r)
			p := r.triple(true)
			if (w <= 255 && p.route != direct) || (w == 256 && p.route != ordinary) {
				t.Fatal(m, w, p.route)
			}
			if w == 160 || w == 191 {
				for i := 1; i < m; i++ {
					copy(r.a[i*r.k:], r.a[:r.k])
				}
				r.reference()
				makeTriple(r)
				p = r.triple(false)
				if p.route != checked || !p.run(r, r.tripleWork(), 0) {
					t.Fatal("missing repair", m, w)
				}
			}
		}
	}
}

func TestTripleCases(t *testing.T) {
	if single.SGEMM == nil {
		t.Skip("needs Accelerate")
	}
	defer single.Start()()
	for _, c := range tripleCases() {
		r := drawRows(c)
		for _, m := range makeTriple(r) {
			if testing.AllocsPerRun(1, m.Run) != 0 {
				t.Fatal(c, m.Name)
			}
		}
		w := r.tripleWork()
		for _, move := range []bool{false, true} {
			p := r.triple(move)
			repl := 0
			for j := range r.b {
				if p.run(r, w, j) {
					repl++
				}
			}
			t.Log(c.name, "move", move, "route", p.route, "exchanges", len(p.swap), "repairs", repl)
		}
	}
}
