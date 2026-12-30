package factorgrid

import (
	"slices"
	"testing"
)

func TestLateRow(t *testing.T) {
	// All three non-base rows are tied in spread. The last row
	// imposes an extra constraint although every cell is a singleton.
	a := []int64{
		2, 2, 2, 2,
		2, 1, 2, 1,
		2, 2, 1, 1,
		2, 1, 1, 1,
	}
	v, _ := source(a, 4, 4)
	d := v.refine(v.order())
	if !slices.Equal(d.radix, []int{2, 2}) || len(d.equations(nil)) != 1 {
		t.Fatal(d)
	}
	if w := v.coordinates(); !slices.Equal(w.radix, []int{4}) {
		t.Fatal(w)
	}
	for i := range a {
		a[i] *= 2
	}
	a[15] = 1
	if w := v.coordinates(); !slices.Equal(w.radix, []int{2, 2}) {
		t.Fatal(w)
	}
}

func TestSetsIgnoreMultiplicity(t *testing.T) {
	// 2 x 3 independent symbols, repeated with unequal frequencies.
	digit := []int{0, 0, 1, 2, 2, 2, 3, 4, 4, 5, 5}
	var a []int64
	for i := range 4 {
		for j, y := range digit {
			z := 1
			if i == 1 {
				z = 2 - y%2
			}
			if i == 2 {
				z = 3 - y/2
			}
			if i == 3 {
				z = 7
			}
			a = append(a, int64(z*(j+1)))
		}
	}
	v, _ := source(a, 4, len(digit))
	d := v.coordinates()
	if !slices.Equal(d.radix, []int{3, 2}) || d.code[0] != 0 || d.rep[0] != 0 || len(d.equations(nil)) != 2 {
		t.Fatal(d)
	}
	for j, y := range digit {
		for k, z := range digit {
			if (d.code[j] == d.code[k]) != (y == z) || (d.code[j]%3 == d.code[k]%3) != (y/2 == z/2) {
				t.Fatal(d)
			}
		}
	}
	if w := v.transpose().coordinates(); len(w.rep) != 3 || w.code[0] != w.code[3] {
		t.Fatal(w)
	}
}

func TestEquations(t *testing.T) {
	d := coordinates{radix: []int{3, 2, 4, 5}, code: make([]int, 120)}
	for i := range d.code {
		d.code[i] = (98 + i) % 120
	}
	d.center(120)
	if d.code[0] != 0 || d.rep[0] != 0 {
		t.Fatal(d)
	}
	used := make([]bool, 120)
	for _, e := range d.equations(nil) {
		w, p, s := d.code[e.word], d.code[e.parent], d.code[e.single]
		if used[w] || p+s != w || p == 0 || s == 0 {
			t.Fatal(e)
		}
		used[w] = true
	}
	for i, e := range used {
		w, nonzero := i, 0
		for _, b := range d.radix {
			if w%b != 0 {
				nonzero++
			}
			w /= b
		}
		if e != (nonzero > 1) {
			t.Fatal(i, e)
		}
	}
}
