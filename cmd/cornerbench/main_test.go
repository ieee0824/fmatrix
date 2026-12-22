package main

import (
	"fmt"
	"slices"
	"testing"

	"fmatrix/corner"
	"fmatrix/internal/fixture"
)

func controlsForTest() []string {
	methods := []string{"triple", "rows", "cols", "degree", "span", "span-rows", "span-cols", "span-first", "first", "entries", "plan", "one-left", "one-right"}
	if dgemm != nil {
		methods = append(methods, "blas", "blas-at", "blas-64")
	}
	return methods
}

func TestAgreement(t *testing.T) {
	names := controlsForTest()
	for _, spec := range []string{"odd:19x13x71", "random:3x31x1", "random:69x33x7", "one:69x69x69", "levels:27x27x27", "skew:64x64x64", "spread:64x64x64", "skew:1x1x1"} {
		b := prepare(load(spec, 512), names)
		// Repeated, with poisoned output, including clipping at a
		// transposed panel boundary.
		for _, s := range b.methods {
			if s.Batch != nil {
				s.Batch(2)
				continue
			}
			for i := range b.dst {
				b.dst[i] = -1
			}
			s.Run()
			b.check(s.Name)
		}
	}
}

func TestGapReference(t *testing.T) {
	g := fixture.Gaps{Before: []int32{5, 4, 1, 5, 0}, After: []int32{4, 5, 5, 2, 1, 3, 1}, K: 5}
	a, b := g.Matrices()
	p := &problem{"gaps:5x5x7", 5, 5, 7, a, b, &g}
	prepare(p, append(controlsForTest(), "gaps"))
}

func TestShapeDegrees(t *testing.T) {
	for h := 1; h <= 11; h++ {
		q := h * h
		for _, label := range []string{"skew", "spread"} {
			p := load(fmt.Sprintf("%s:%dx%dx%d", label, q, q, q), uint64(919+h))
			a, b := must(corner.Pack(p.a, q, q)), must(corner.Pack(p.b, q, q))
			for _, c := range []*corner.Matrix{a, b} {
				if c.Count() != q*h+q-h {
					t.Fatal(c.Count(), label, q)
				}
				rows, cols := make([]int, q), make([]int, q)
				for _, e := range c.Entries(nil) {
					if e.Value%2 != 0 {
						rows[e.Row]++
						cols[e.Col]++
					}
				}
				if slices.Min(rows) != 1 || slices.Max(rows) != 1 || slices.Min(cols) != 1 || slices.Max(cols) != 1 {
					t.Fatal("not a permutation mod two")
				}
			}
			counts := must(corner.Prepare(a, b)).Counts()
			want := uint64(2*q*q - q)
			if label == "spread" {
				want = uint64(h*q*q + (q-h)*(q-h))
			}
			if counts.Rows+counts.Cols != want {
				t.Fatal(q, label, counts, want)
			}
		}
	}
}

func TestPanelShape(t *testing.T) {
	data := []int32{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	got := panels(data, 5, 2, 3)
	if !slices.Equal(got, []float64{1, 3, 5, 2, 4, 6, 7, 9, 8, 10}) {
		t.Fatal(got)
	}
}

func TestSharp(t *testing.T) {
	for h := 2; h <= 16; h++ {
		v := prepare(load(fmt.Sprintf("sharp:%dx%dx%d", h+1, h*h, h+1), 441), controlsForTest())
		a, r := v.meta["degree"].c, v.meta["rows"].c
		if 2*r.Rows != uint64(h+1)*(a.Rows+a.Cols) {
			t.Fatal(h, a, r)
		}
	}
}

func TestSameDegreesDifferentSpans(t *testing.T) {
	for h := 2; h <= 9; h++ {
		q := h * h
		for _, family := range []string{"blocks", "shuffle"} {
			v := prepare(load(fmt.Sprintf("%s:%dx%dx%d", family, q, q, q), 441), controlsForTest())
			d, s := v.meta["degree"].c, v.meta["span"].c
			length := h - 2
			if family == "shuffle" {
				length = h*h - h - 1
			}
			if d.Rows+d.Cols != uint64(h*q*q) || s.Visits != uint64(q*h*length) {
				t.Fatal(h, d, s)
			}
		}
	}
}
