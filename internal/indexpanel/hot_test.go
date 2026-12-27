//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestHotNearest(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 697))
	for _, width := range []int{10, 19, 32, 33, 69, 128} {
		var ids []byte
		for _, j := range rng.Perm(128)[:width] {
			ids = append(ids, byte(j))
		}
		for _, n := range []int{257, 386, 768} {
			rows := make([]peelMask, n)
			// Ten identifying bits, including many one-bit neighbours.
			for i := range rows {
				for j, id := range ids {
					if j < 10 && i>>j&1 != 0 || j >= 10 && i%7 == 0 && rng.IntN(2) != 0 {
						rows[i].set(int(id))
					}
				}
			}
			for i := range n {
				for range rng.IntN(4) {
					rows = append(rows, rows[i])
				}
			}
			rng.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
			s := hotBook{id: make([]uint16, len(rows))}
			got := s.evaluate(rows, ids, n)
			if got <= 0 {
				t.Fatal("cost", width, n)
			}
			for j := 1; j < n; j++ {
				if s.less(s.order[j-1], s.order[j]) >= 0 {
					t.Fatal("order", j)
				}
			}
			total := 0
			for row, x := range rows {
				u := s.id[row]
				if x != s.words[u] {
					t.Fatal("index")
				}
				if s.rank[u] < 256 {
					if s.nearest[u] != u {
						t.Fatal("changed frequent word")
					}
					continue
				}
				d := 129
				var ref uint16
				for _, v := range s.order[:256] {
					diff := anchorXor(x, s.words[v]).width()
					if diff < d {
						d, ref = diff, v
					}
				}
				if ref != s.nearest[u] {
					t.Fatal("neighbour", row, width, n)
				}
				total += d
			}
			if got != total {
				t.Fatal(got, total)
			}
		}
	}
}

func TestHotProduct(t *testing.T) {
	const k = 128
	rng := rand.New(rand.NewPCG(20261228, 80))
	pos, neg := 0, 0
	for _, m := range []int{1, 257, 1021, 4097, 16384} {
		a := make([]int8, m*k)
		for i := range m {
			for j := range 3 {
				x := byte(rng.Uint32())
				for b := range 8 {
					z := int8(x >> b & 1)
					a[i*k+j*42+b*5] = z
					a[i*k+j*42+b*5+1] = z
				}
				if i%73 == j {
					a[i*k+j*42+1] ^= 1
				}
			}
			a[i*k+127] = int8(a[i*k+84])
		}
		before := slices.Clone(a)
		for _, limit := range []int{1, 4, 0} {
			p, info, err := PackHot(a, m, k, limit)
			if err != nil || !slices.Equal(before, a) || info.Lower > info.Fee || limit == 0 && info.Lower != info.Fee {
				t.Fatal("plan", m, limit, err)
			}
			count := 0
			for _, x := range info.Errors {
				count += x
			}
			if p.Corrections() != count || p.base.Groups() != info.Count {
				t.Fatal("size")
			}
			if count > 0 {
				pos += int(p.fix[0])
				neg += count - int(p.fix[0])
			}
			checkVoteProduct(t, p, before, m, k, limit)
		}
	}
	if pos == 0 || neg == 0 {
		t.Fatal("signs", pos, neg)
	}
}

func TestHotShape(t *testing.T) {
	p, info, err := PackHot(make([]int8, 8), 1, 8, 0)
	if err != nil || p.Corrections() != 0 || info.Count != 1 || info.Fee != 19 {
		t.Fatal(info, err)
	}
	for _, x := range []struct{ m, k, budget int }{
		{0, 8, 0}, {-1, 8, 0}, {16385, 8, 0}, {1, 8, -1}, {1, 7, 1}, {1, 136, 1}, {2, 8, 1},
	} {
		if _, _, err := PackHot(make([]int8, 8), x.m, x.k, x.budget); err != ErrShape {
			t.Fatal(x, err)
		}
	}
	if _, _, err := PackHot([]int8{0, 0, 0, 0, 0, 0, 0, 2}, 1, 8, 1); err != ErrShape {
		t.Fatal("nonbinary")
	}
}
