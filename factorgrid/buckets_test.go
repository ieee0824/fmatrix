package factorgrid

import (
	"math"
	"math/rand/v2"
	"testing"
)

func TestBuckets(t *testing.T) {
	rng := rand.New(rand.NewPCG(193, 12))
	for z := range 100 {
		n := 257
		a := make([]int64, 2*n)
		for y := range n {
			a[y], a[n+y] = rng.Int64N(math.MaxInt64)+1, rng.Int64N(math.MaxInt64)+1
			if y%3 == 1 {
				a[y], a[n+y] = int64(7*y), int64(11*y)
			}
		}
		v, _ := source(a, 2, n)
		b := buckets{}
		cells := make([]int, n)
		head := make([]int, 1+z%16)
		for i := range cells {
			cells[i] = rng.IntN(len(head))
		}
		link := make([]int, n)
		list := b.radix(v, 1, cells, head, link, make([]value, 0, n))
		for y := range n {
			if v.ratio(1, y).cmp(list[link[y]].r) != 0 {
				t.Fatal("bad node")
			}
			for k := range y {
				eq := cells[y] == cells[k] && v.ratio(1, y).cmp(v.ratio(1, k)) == 0
				if eq != (link[y] == link[k]) {
					t.Fatal("bad class", z, y, k)
				}
			}
		}
	}
}

func TestLongList(t *testing.T) {
	n := 4096
	a := make([]int64, 2*n)
	for i := range n {
		a[i] = 3
		a[i+n] = int64(i + 1)
	}
	v, _ := source(a, 2, n)
	var b buckets
	list := b.sets(v, 1, make([]int, n), make([]int, 1), make([]int, n), make([]value, 0, n))
	if len(b.src) != n || len(list) != n {
		t.Fatal("missing fallback")
	}
	d, err := Analyze(a, 2, n)
	if err != nil || d.Height != 2 || d.Width != n || len(d.Axes) != 1 {
		t.Fatal("long list", err)
	}
	checkRun(t, a, 2, n, rand.New(rand.NewPCG(193, 13)))
}
