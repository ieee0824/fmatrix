package cutplan

import (
	"math/rand/v2"
	"testing"
)

func checkPairs(t *testing.T, a matrix) {
	if a.rows == 0 {
		return
	}
	seq := pairLayers(a)
	if len(seq) != max(1, 4*a.rows-4) {
		t.Fatal("layer count", len(seq))
	}
	d := eye(a.rows)
	for k, layer := range seq {
		used := make([]bool, a.rows)
		for _, p := range layer {
			if used[p.i] || used[p.j] {
				t.Fatal("overlap", k, p.i, p.j)
			}
			used[p.i], used[p.j] = true, true
			p.rows(d)
		}
	}
	if !a.equal(d) {
		t.Fatalf("wrong pair product at order %d", a.rows)
	}
}

func checkRows(t *testing.T, a matrix) int {
	u, v, r := compressRows(a)
	d := u.mul(a)
	if !u.mul(v).equal(eye(a.rows)) || !v.mul(d).equal(a) {
		t.Fatal("inverse mismatch")
	}
	pivot := -1
	for i := range a.rows {
		first := a.cols
		for j := range a.cols {
			if d.at(i, j).Sign() != 0 {
				first = j
				break
			}
		}
		if (i >= r) != (first == a.cols) || i < r && first <= pivot {
			t.Fatal("invalid row basis")
		}
		pivot = first
	}
	return r
}

func enumerated(m, n, id, radix int) matrix {
	d := zeros(m, n)
	for i := range d.v {
		d.v[i].SetInt64(int64(id%radix - (radix-1)/2))
		id /= radix
	}
	return d
}
func sample(rng *rand.Rand, m, n int) matrix {
	d := zeros(m, n)
	for i := range d.v {
		d.v[i].SetInt64(rng.Int64N(11) - 5)
	}
	return d
}
func TestPairLayers(t *testing.T) {
	for id := range 19683 {
		a := enumerated(3, 3, id, 3)
		checkPairs(t, a)
		checkRows(t, a)
	}
	rng := rand.New(rand.NewPCG(181, 7))
	for q := 1; q <= 12; q++ {
		for r := 0; r <= q; r++ {
			a := sample(rng, q, r).mul(sample(rng, r, q))
			if got := checkRows(t, a); got > r {
				t.Fatal("rank increased")
			}
			checkPairs(t, a)
		}
	}
	for i := range 10 {
		d := sample(rng, 4, 4)
		d.at(i%4, i/4).Lsh(d.at(i%4, i/4), 117)
		checkPairs(t, d)
	}
}
