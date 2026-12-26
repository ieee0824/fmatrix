//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
)

func TestAdjacentNumbering(t *testing.T) {
	var seen [128][128]bool
	id := 0
	for _, r := range adjacentRuns {
		for i := range r.rows {
			for j := range r.width + r.step*i {
				x, y := r.x+j, r.y+i
				if !(x < y) || seen[x][y] || adjacentRank(uint32(x), uint32(y)) != uint32(id) ||
					(id < 1984) != (x/32 == y/32) || (id < 4032) != (x/64 == y/64) {
					t.Fatal(id, x, y)
				}
				seen[x][y] = true
				id++
			}
		}
	}
	if id != 8128 {
		t.Fatal(id)
	}
}

func TestAdjacentPlacements(t *testing.T) {
	var cols []byte
	for i := 0; i <= 16; i++ {
		for j := 0; j <= 16-i; j++ {
			for k := 0; k <= 16-i-j; k++ {
				for q, n := range []int{i, j, k, 16 - i - j - k} {
					for x := range n {
						cols = append(cols, byte(q*32+2*x))
					}
				}
			}
		}
	}
	if len(cols) != 969*16 {
		t.Fatal("quarter splits")
	}
	cols = append(cols, quotaColumns(8192)...)
	m := len(cols) / 16
	plain, err := PackAdjacent(cols, m, 128, 16, false)
	if err != nil {
		t.Fatal(err)
	}
	vec, err := PackAdjacent(cols, m, 128, 16, true)
	if err != nil {
		t.Fatal(err)
	}
	var orders [8][8]bool
	for i := range m {
		r := cols[16*i : 16*i+16]
		lo, hi := 9999, 0
		var want [8]uint32
		for j := range 8 {
			x, y := int(r[2*j]), int(r[2*j+1])
			val := (x^y)*8 + j
			lo, hi = min(lo, val), max(hi, val)
			want[j] = adjacentRank(uint32(x), uint32(y))
		}
		orders[lo&7][hi&7] = true
		w := plain.words[3*i : 3*i+3]
		u := vec.words[3*i : 3*i+3]
		got := adjacentIDs(w)
		if !slices.Equal(w, u) || got[0] >= 1984 || got[1] >= 8128 {
			t.Fatalf("row %d %v scalar=%x (%v) vector=%x (%v)", i, r, w, got, u, adjacentIDs(u))
		}
		for _, v := range got[2:] {
			if v >= 4032 {
				t.Fatal(v)
			}
		}
		slices.Sort(want[:])
		slices.Sort(got[:])
		if got != want {
			t.Fatal("lost pair", i, got, want)
		}
	}
	for i, r := range orders {
		for j, ok := range r {
			if (i != j) != ok {
				t.Fatal("uncovered permutation", i, j)
			}
		}
	}
}

func TestAdjacentProduct(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4, 7, 63, 64, 65, 129, 513, 4096} {
		cols := quotaColumns(m)
		raw := slices.Clone(cols)
		p, err := PackAdjacent(raw, m, 128, 16, true)
		if err != nil || p.Bytes() != 12*m || p.WorkLen4() != 16256 {
			t.Fatal(err)
		}
		clear(raw)
		for j := range 3 {
			checkNarrowProduct(t, m, cols, p.Schedule(j))
		}
	}
}

func TestAdjacentInvalid(t *testing.T) {
	c := quotaColumns(65)
	for _, start := range []int{0, 32 * 16, 64 * 16} {
		for j := range 16 {
			v := c[start+j]
			wrong := []byte{128, 255}
			if j > 0 {
				wrong = append(wrong, c[start+j-1])
			}
			if j < 15 {
				wrong = append(wrong, c[start+j+1])
			}
			for _, x := range wrong {
				c[start+j] = x
				if _, err := PackAdjacent(c, 65, 128, 16, true); err != ErrShape {
					t.Fatal(start, j, x)
				}
			}
			c[start+j] = v
		}
	}
}
