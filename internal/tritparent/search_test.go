package tritparent_test

import (
	"encoding/binary"
	"math/rand"
	"reflect"
	"slices"
	"testing"

	"fmatrix/internal/tritparent"
)

// Scalar nearest-neighbor oracle, using signed coefficients instead of bitsets.
func literal(a []int8, i int, wide, short bool) (dist, terms int) {
	r := a[128*i : 128*i+128]
	for _, x := range r {
		if x != 0 {
			terms++
		}
	}
	n := terms
	for d := 1; d <= min(i, 256); d++ {
		u := 0
		for j, x := range r {
			y := a[128*(i-d)+j]
			switch {
			case x == y:
			case !wide && x == -y:
				u += 2
			default:
				u++
			}
		}
		if u < terms && (short && u <= 30 || !short && n-u >= 2) {
			dist, terms = d, u
		}
	}
	return
}

func distance(p tritparent.Plan, i int) int {
	return int(binary.LittleEndian.Uint16(p.Hints[2*i:]))
}

func TestParentOracle(t *testing.T) {
	var w, full, folded, small tritparent.Workspace
	rng := rand.New(rand.NewSource(2162821))
	for _, m := range []int{1, 2, 3, 31, 255, 256, 257, 320, 4096, 1, 275} {
		a := make([]int8, 128*m)
		for i := range m {
			r := a[128*i : 128*i+128]
			weight := []int{0, 1, 2, 3, 8, 30, 31, 32, 33, 65, 127, 128}[i%12]
			for _, j := range rng.Perm(128)[:weight] {
				r[j] = int8(rng.Intn(2)*2 - 1)
			}
			if i > 1 && i%5 == 0 {
				j := i - 1 - rng.Intn(min(i, 256))
				copy(r, a[j*128:j*128+128])
			}
		}
		before := slices.Clone(a)
		p, err := w.Search(a, m)
		v, e := full.SearchAll(a, m)
		f, ef := folded.SearchFold(a, m)
		q, eq := small.SearchEscape(a, m)
		if err != nil || e != nil || eq != nil || ef != nil || !reflect.DeepEqual(p, f) || !reflect.DeepEqual(p, v) || !slices.Equal(a, before) {
			t.Fatalf("search m=%d %v %v %v", m, err, e, eq)
		}
		if p.Escape.Hints != nil || &p.Ref2.Hints[0] != &p.EscapeRef.Hints[0] ||
			p.EscapeRef.Left != q.Left || p.EscapeRef.Total < q.Total ||
			p.EscapeRef.Left > p.Escape.Left || p.EscapeRef.Total > p.Escape.Total {
			t.Fatalf("dominance m=%d", m)
		}
		if m == 4096 {
			continue
		}
		for k, plan := range []tritparent.Plan{p.Ref2, p.Ref4, q} {
			var total, used int
			for i := range m {
				d, l := literal(a, i, k == 1, k == 2)
				if d != distance(plan, i) {
					t.Fatalf("m=%d mode=%d row=%d got %d want %d", m, k, i, distance(plan, i), d)
				}
				total += l
				if d != 0 {
					used++
				}
			}
			if cap(plan.Hints) != 2*m || plan.Terms != total || plan.Refs != used {
				t.Fatalf("plan counts m=%d mode=%d", m, k)
			}
		}
	}
}

func TestParentLimits(t *testing.T) {
	var w tritparent.Workspace
	for _, d := range []int{1, 255, 256, 257} {
		a := make([]int8, 128*(d+1))
		a[0], a[127] = 1, -1
		copy(a[128*d:], a[:128])
		v, e := w.Search(a, d+1)
		want := d
		if d > 256 {
			want = 0
		}
		if e != nil || distance(v.Ref2, d) != want || distance(v.Ref4, d) != want {
			t.Fatalf("distance d=%d", d)
		}
	}
	for _, x := range []struct{ n, common, old, opt int }{
		{1, 1, 0, 1}, {2, 1, 0, 1}, {31, 1, 0, 1}, {32, 1, 0, 0}, {32, 2, 1, 1},
		{33, 2, 1, 0}, {128, 2, 1, 0}, {128, 1, 0, 0}, {128, 128, 1, 1},
	} {
		var a [256]int8
		for i := range x.n {
			a[128+i] = 1
		}
		for i := range x.common {
			a[i] = 1
		}
		v, e := w.Search(a[:], 2)
		if e != nil || distance(v.Ref2, 1) != x.old || distance(v.Ref4, 1) != x.old {
			t.Fatalf("ref %+v", x)
		}
		z, err := w.SearchEscape(a[:], 2)
		if err != nil || distance(z, 1) != x.opt ||
			z.Left != v.EscapeRef.Left || z.Total > v.EscapeRef.Total {
			t.Fatalf("escape %+v", x)
		}
	}
}

func TestParentMismatchAndTie(t *testing.T) {
	// For row 2, two sign flips cost four or two, while three changes
	// of support cost three in both layouts. The parents must differ.
	var a [5 * 128]int8
	copy(a[:], []int8{-1, -1, 1, 1, 1, 1, 1})
	copy(a[128:], []int8{0, 0, 0, 1, 1, 1, 1})
	copy(a[256:], []int8{1, 1, 1, 1, 1, 1, 1})
	copy(a[384:], a[256:384])
	copy(a[512:], a[256:384])
	var w tritparent.Workspace
	v, err := w.Search(a[:], 5)
	if err != nil || distance(v.Ref2, 2) != 1 || distance(v.Ref4, 2) != 2 ||
		distance(v.Ref2, 4) != 1 || distance(v.Ref4, 4) != 1 {
		t.Fatalf("incorrect metric or recency %+v", v)
	}
}

func TestParentFoldCollisions(t *testing.T) {
	// Columns 0 and 64 share the same bit in the projection. The closer
	// candidate in row order has two changes there, not one. Test both
	// support changes and opposite signs.
	for _, flip := range []bool{false, true} {
		var a [3 * 128]int8
		for _, j := range []int{0, 1, 2, 3, 4, 64, 65} {
			a[j], a[128+j], a[256+j] = 1, 1, 1
		}
		a[1] = 0
		a[128], a[128+64] = 0, 0
		h := 2
		if flip {
			a[2], a[3] = 0, 0
			a[128], a[128+64] = -1, -1
			h = 1
		}
		var w tritparent.Workspace
		p, err := w.SearchFold(a[:], 3)
		if err != nil || distance(p.Ref2, 2) != 2 || distance(p.Ref4, 2) != h {
			t.Fatalf("projection flip=%t: %+v", flip, p)
		}
		v, err := w.SearchEscape(a[:], 3)
		if err != nil || distance(v, 2) != 2 {
			t.Fatalf("short projection flip=%t: %+v", flip, v)
		}
	}
}

func TestParentReject(t *testing.T) {
	var w tritparent.Workspace
	check := func(a []int8, m int) {
		t.Helper()
		if _, e := w.Search(a, m); e != tritparent.ErrInput {
			t.Fatal("Search accepted")
		}
		if _, e := w.SearchAll(a, m); e != tritparent.ErrInput {
			t.Fatal("SearchAll accepted")
		}
		if _, e := w.SearchFold(a, m); e != tritparent.ErrInput {
			t.Fatal("SearchFold accepted")
		}
		if _, e := w.SearchEscape(a, m); e != tritparent.ErrInput {
			t.Fatal("SearchEscape accepted")
		}
	}
	check(nil, 0)
	check(nil, -1)
	check(make([]int8, 129), 1)
	check(make([]int8, 128), 2)
	check(make([]int8, 4097*128), 4097)
	for _, j := range []int{0, 63, 64, 127, 128, 383} {
		a := make([]int8, 384)
		for _, x := range []int8{-128, -2, 2, 127} {
			a[j] = x
			check(a, 3)
		}
	}
}
