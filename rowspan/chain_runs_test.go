package rowspan

import (
	"math/rand/v2"
	"testing"
)

func markRange(w []uint32, x, n int) {
	for i := x; i < x+n; i++ {
		w[i/32] |= 1 << uint(i%32)
	}
}

func TestChainSeparated(t *testing.T) {
	var left, right ChainSolver
	checked := 0
	compare := func(n int, w []uint32, mandatory bool) {
		for _, step := range []int{1, 2} {
			for _, obj := range []Objective{Loops, Bytes} {
				v := newPrice(obj)
				a, ok := left.separated(n, step, w, v)
				if !ok {
					if mandatory {
						t.Fatalf("unexpected fallback width=%d step=%d mask=%x", n, step, w)
					}
					continue
				}
				b := right.scan((n+7)&^7, step, w, v)
				got := auditChain(t, a, w, n, step)
				if want := auditChain(t, b, w, n, step); got != want || a.Exceptions != b.Exceptions {
					t.Fatalf("width %d step %d obj %d mask %x shortcut %+v scan %+v", n, step, obj, w, a, b)
				}
				if checked%251 == 0 && tiledReference(w, n, step, obj) != got {
					t.Fatal("reference mismatch", n, step, obj, w, a)
				}
				checked++
			}
		}
	}
	for x := 0; x < 4; x++ {
		for m := 1; m <= 24; m++ {
			for n := 1; n <= 24; n++ {
				for _, gap := range []int{5, 13, 14, 15, 16, 17} {
					width := x + m + gap + n
					w := make([]uint32, (width+31)/32)
					markRange(w, x, m)
					markRange(w, x+m+gap, n)
					compare(width, w, gap >= 15)
					if gap >= 13 {
						markRange(w, x+m+gap/2, 1)
						compare(width, w, false)
					}
				}
			}
		}
	}
	rng := rand.New(rand.NewPCG(471889, 34577))
	for range 12000 {
		var mask [128]uint32
		x := rng.IntN(8)
		runs := 1 + rng.IntN(20)
		for j := range runs {
			if j != 0 {
				gap := 16 + rng.IntN(10)
				if rng.IntN(3) == 0 {
					markRange(mask[:], x+5+rng.IntN(gap-10), 1)
				}
				x += gap
			}
			length := 4 + rng.IntN(49)
			markRange(mask[:], x, length)
			x += length
		}
		x += rng.IntN(8)
		compare(x, mask[:(x+31)/32], true)
	}
	t.Log("separated vs generic", checked)
}

func TestChainRejectShortGap(t *testing.T) {
	var solver ChainSolver
	for _, pair := range [][2]int{{0, 8}, {0, 14}, {7, 12}} {
		mask := []uint32{0, 0}
		markRange(mask, pair[0], 7)
		markRange(mask, pair[0]+7+pair[1], 8)
		if _, ok := solver.separated(64, 1, mask, newPrice(Loops)); ok {
			t.Fatal("gap too short")
		}
	}
	mask := []uint32{0, 0}
	for _, seg := range [][2]int{{0, 8}, {14, 2}, {27, 7}} {
		markRange(mask, seg[0], seg[1])
	}
	if _, ok := solver.separated(64, 1, mask, newPrice(Bytes)); ok {
		t.Fatal("more than one interior exception")
	}
}
