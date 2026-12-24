package intproduct

import (
	"math"
	"slices"
	"testing"
)

func TestGapRows(t *testing.T) {
	for _, k := range []int{1, 3600, math.MaxInt32} {
		x := []int32{int32(k), 0, int32(k) / 2, 0, int32(k) - 1}
		for _, n := range []int{1, 3, 5} {
			a := make([]int64, len(x)*n)
			b := slices.Clone(a)
			Gaps(a, x, x[:n], k)
			for i := range b {
				b[i] = -1
			}
			GapRows(b, x, x[:n], k)
			if !slices.Equal(a, b) {
				t.Fatal(k, n, a, b)
			}
		}
	}
}

func TestDotRows(t *testing.T) {
	const m, n = 3, 5
	for k := 0; k < 150; k++ {
		a, b, bt := make([]int32, m*k), make([]int32, k*n), make([]int32, n*k)
		for i := range a {
			a[i] = int32(uint32(i+1) * 0x75457a9d)
		}
		for i := range b {
			b[i] = int32(uint32(15-i) * 0x9e3779b9)
			bt[(i%n)*k+i/n] = b[i]
		}
		got, want := make([]int64, m*n), make([]int64, m*n)
		Triple(want, a, b, m, k, n)
		DotRows(got, a, bt, m, k, n)
		if !slices.Equal(got, want) {
			t.Fatal(k, got, want)
		}
	}
}

func TestMergeRows(t *testing.T) {
	const m, n = 10, 11
	for k := 1; k <= 150; k++ {
		a, b := make([]int32, m*k), make([]int32, n*k)
		for i := range a {
			a[i] = int32((i%k)/(1+i/k) - 6)
		}
		for i := range b {
			b[i] = int32(112 - (i%k)/(1+i/k))
		}
		x, y := PackIntervals(a, k), PackIntervals(b, k)
		got, want := make([]int64, m*n), make([]int64, m*n)
		DotRows(want, a, b, m, k, n)
		clear(a)
		clear(b)
		MergeRows(got, x, y)
		if !slices.Equal(got, want) {
			t.Fatal(k, got, want)
		}
	}
}
