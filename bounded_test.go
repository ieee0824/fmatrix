package fmatrix

import (
	"math/rand/v2"
	"slices"
	"testing"
	"unsafe"
)

func TestBoundedDictionary(t *testing.T) {
	var work DictionaryWorkspace
	if unsafe.Sizeof(work) != 10240 {
		t.Fatal("unexpected working set")
	}
	rng := rand.New(rand.NewPCG(2718, 2818))
	for _, dim := range [][5]int{{0, 0, 0, 1, 1}, {8, 0, 3, 1, 1}, {2, 67, 3, 2, 32}, {64, 64, 64, 6, 32}, {100, 135, 17, 3, 65}, {400, 131, 16, 137, 65}, {512, 192, 11, 129, 64}, {620, 200, 9, 257, 200}, {121, 16, 0, 8, 16}} {
		m, k, n, v, width := dim[0], dim[1], dim[2], dim[3], dim[4]
		book := make([]float32, k*v)
		for i := range book {
			book[i] = float32(rng.IntN(16) + 1)
		}
		a, b := make([]float32, m*k), make([]float32, k*n)
		for i := 0; i < m; i++ {
			for j := 0; j < k; j++ {
				a[i*k+j] = book[((i+j/width)%v)*k+j] * []float32{-1, 2, -2, 1}[(i+j/width)%4]
				if j == 17 && i%7 == 3 {
					a[i*k+j] += .125
				}
			}
		}
		for i := range b {
			b[i] = float32(rng.IntN(9) - 4)
		}
		got, want := make([]float32, m*n), make([]float32, m*n)
		Blocked(want, a, b, m, k, n)
		for _, build := range []func([]float32, int, int, int) *Dictionary{Literal, Scaled, Compress, Patch} {
			d := build(a, m, k, width)
			if v == 257 && d.Rows() > 0 && d.Rows() <= 256 {
				t.Fatal("missing split group")
			}
			for i := range got {
				got[i] = 123
			}
			work.Mul(got, d, b, n)
			if !slices.Equal(got, want) {
				t.Fatalf("dimensions %v, rows %d", dim, d.Rows())
			}
		}
	}
}
func TestBoundedAllocs(t *testing.T) {
	var w DictionaryWorkspace
	a, b, c := make([]float32, 128*64), make([]float32, 64*10), make([]float32, 128*10)
	d := Compress(a, 128, 64, 32)
	if count := testing.AllocsPerRun(25, func() { w.Mul(c, d, b, 10) }); count != 0 {
		t.Fatal(count)
	}
}
