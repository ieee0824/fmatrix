//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestUsedSpecialLanes(t *testing.T) {
	b := []int8{-128, 2, -5, 127, -128, -7, 33, 127}
	// Four distinct sums. The second and third lanes swap on ARM1176.
	for _, interleaved := range []bool{false, true} {
		var out [2]uint32
		usedSpecial(out[:], b, 0, 4, interleaved)
		got := [4]int16{int16(out[0]), int16(out[0] >> 16), int16(out[1]), int16(out[1] >> 16)}
		want := [4]int16{-256, -5, 28, 254}
		if interleaved {
			want[1], want[2] = want[2], want[1]
		}
		if got != want {
			t.Fatal(interleaved, got, want)
		}
	}
}

// A permutation or a duplicate zero can hide a lost atom. Check each new
// index against the old support before testing the product.
func TestUsedEverySupport(t *testing.T) {
	ref, _ := offsetReference(t, Rank5)
	var zero, specials bool
	var seen [9678]bool
	for rot := range localRotations() {
		eachLocalShape(t, rot, func(cols []byte, count int) {
			m := len(cols) / 16
			q, err := PackOffsets(cols, m, 128, 16, Rank5)
			if err != nil {
				t.Fatal(err)
			}
			p, err := PackUsedRanks(cols, m, 128, 16)
			if err != nil {
				t.Fatal(err)
			}
			if p.Bytes() != 5*m+56+2*len(p.pairs) || len(p.pairs) != cap(p.pairs) {
				t.Fatal("plan")
			}
			u := p.WorkLen4()/2 - usedKeep
			if u < 1 || u > min(3*m, 9665) {
				t.Fatal("size", m, u)
			}
			reverse := make([]int, u)
			var index [9678]int
			zero = zero || p.count[0]&usedFlag != 0
			for i := 1; i < 28; i += 2 {
				specials = specials || p.count[i]&usedFlag != 0
			}
			for j := range m {
				src, _ := q.ranks(j)
				dst, _ := p.rows.ranks(j)
				for k, x := range src[:3] {
					seen[x] = true
					if ref[x] == (foldSet{}) {
						x = 0
					}
					d := dst[k]
					if d >= u || (reverse[d] != 0 && reverse[d] != x+1) || (index[x] != 0 && index[x] != d+1) {
						t.Fatal("rank collision", x, d)
					}
					reverse[d], index[x] = x+1, d+1
				}
			}
			if slices.Contains(reverse, 0) {
				t.Fatal("unreferenced entry")
			}
			checkLocalProduct(t, "used", p, cols, count+rot)
			// Compare every generated entry on another right input.
			b := windowRight(670 + count + rot)
			w := make([]uint32, p.WorkLen4())
			qw := make([]uint32, q.WorkLen4())
			p.fill(w, b, quotaNative(b, w))
			q.fill(qw, b, false)
			for d, x := range reverse {
				if w[2*d] != qw[2*x-2] || w[2*d+1] != qw[2*x-1] {
					t.Fatal("wrong half table", d, x)
				}
			}
		})
	}
	if !zero || !specials {
		t.Fatal("missing witness")
	}
	if localRotations() == 128 {
		// The set of useful ordinary masks excludes some placements,
		// but every one of the 1,486 crossing atoms must be reachable.
		if slices.Contains(seen[8192:], false) {
			t.Fatal("unused crossing")
		}
	}
}

func TestUsedEdges(t *testing.T) {
	var p *UsedRanks
	if p.Mul4(nil, nil, nil) != ErrShape || new(UsedRanks).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for x := range 128 {
		row := make([]byte, 16)
		for i := range 16 {
			row[i] = byte((x + i) & 127)
		}
		slices.Sort(row)
		q, err := PackUsedRanks(row, 1, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		checkLocalInvalid(t, q, 1)
		checkLocalProduct(t, "one", q, row, x)
		tile := slices.Repeat(row, 32)
		all, err := PackUsedRanks(tile, 32, 128, 16)
		if err != nil || all.WorkLen4() != q.WorkLen4() || all.Bytes() != q.Bytes()+5*31 {
			t.Fatal("reuse", err)
		}
		checkLocalProduct(t, "many", all, tile, x+8)
	}
	if _, err := PackUsedRanks([]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 24}, 1, 128, 16); err != ErrShape {
		t.Fatal("nonlocal")
	}
}
