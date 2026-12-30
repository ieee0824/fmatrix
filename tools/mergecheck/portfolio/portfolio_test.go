package main

import (
	"math/rand"
	"testing"
)

func TestExamples(t *testing.T) {
	lib, rows, x := six()
	all := trees(0, 6)
	if len(all) != 42 {
		t.Fatal("expected all 42 ordered trees")
	}
	r, c := verify(rows, x, lib, all)
	if c[0] != 7 || c[1] != 7 || r.price != 6 || r.trials != 12 || r.pruned != 11 || r.bundles != 4 {
		t.Fatalf("six columns: costs %v, result %+v", c, r)
	}
	lib, rows, x = alternating()
	r, c = verify(rows, x, lib, nil)
	closed := price(rows, x, divide(blocks(6, false, true), nil))
	if c[0] != 220 || c[1] != 210 || r.price != 152 || r.trials != 304 || r.pruned != 157 || r.bundles != 97 || closed != 158 {
		t.Fatalf("alternating: costs %v, result %+v, closed %d", c, r, closed)
	}
}

func TestAllPhases(t *testing.T) {
	const b, k = 2, 4
	rows, x := example(b, k)
	lib := []*tree{blocks(k, false, false), blocks(k, true, false)}
	for pattern := 0; pattern < 81; pattern++ {
		p := pattern
		want := [3]int{1 << b, 1 << b, 1 << b}
		for j := 0; j < k; j++ {
			h := p % 3
			copy(x[6*j:], phase[h][:])
			p /= 3
			if h == 0 {
				for i := range want {
					want[i] += 18
				}
				continue
			}
			bad := 20 + 4*(1<<min(b, j+1))
			if j == 0 {
				bad = 26
			}
			want[h-1] += 24
			want[2-h] += bad
			want[2] += 24
		}
		r, c := verify(rows, x, lib, nil)
		if [3]int{c[0], c[1], r.price} != want {
			t.Fatalf("pattern %d: costs %v, hybrid %d, want %v", pattern, c, r.price, want)
		}
	}
}

func TestCommonBypass(t *testing.T) {
	// The value of x0+x1 is both an output and a possible internal value
	// of x0+x1+x2. The first row skips the whole middle region. Include
	// zero, singleton, opposite and self-opposite coefficient classes.
	const low = -1 << 63
	rows := []vector{
		{1, 1, 0, 0, 0, -1}, {1, 1}, {1, 1, 1}, {-1, -1, -1},
		{low, 0, 1}, {low, 0, -1}, {low}, {}, {0, 0, 0, 0, 0, 1},
	}
	lib, _, _ := six()
	all := trees(0, 6)
	for _, x := range []vector{{}, {1, -1, 2, 0, 0, 5}, {1, 3, low, 0, 0, -4}, {low, low, -1}} {
		verify(rows, x, lib, all)
	}
}

func TestEnumeratedLibraries(t *testing.T) {
	rng := rand.New(rand.NewSource(613))
	alphabet := []int64{0, 0, 0, 1, -1, 2, -2, -1 << 63, 1<<63 - 1}
	for d := 1; d <= 6; d++ {
		all := trees(0, d)
		random := func() vector {
			var r vector
			for j := 0; j < d; j++ {
				r[j] = alphabet[rng.Intn(len(alphabet))]
			}
			return r
		}
		// Every pair up to four leaves. At five and six leaves also
		// exercise three-member menus and empty output lists.
		if d <= 4 {
			for _, a := range all {
				for _, b := range all {
					verify([]vector{random(), random(), random()}, random(), []*tree{a, b}, all)
				}
			}
		}
		for q := 0; q < 48; q++ {
			rows := make([]vector, q%8)
			for i := range rows {
				rows[i] = random()
			}
			lib := make([]*tree, 2+q%2)
			for i := range lib {
				lib[i] = all[rng.Intn(len(all))]
			}
			verify(rows, random(), lib, all)
		}
	}
}
