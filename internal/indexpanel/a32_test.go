//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestA32DistantBetter(t *testing.T) {
	// 31 has five ones. The all-ones key requires four subtractions.
	// Zero requires five additions, but saves three A32 instructions.
	ids := make([]byte, 17)
	for j := range ids {
		ids[j] = byte(j)
	}
	rows := []peelMask{{31}}
	for i := range 256 {
		x := uint32(i) << 9
		if i == 255 {
			x = 511
		}
		rows = append(rows, peelMask{x}, peelMask{x})
	}
	s := hotBook{id: make([]uint16, len(rows))}
	for _, test := range []struct {
		rule         A32Rule
		cost, events int
		value        uint32
	}{
		{A32Hamming, 68, 4, 511}, {A32Signed, 65, 5, 0},
	} {
		cost, n := s.chargeA32(rows, ids, 257, test.rule)
		if cost != test.cost || n != test.events || s.words[s.nearest[s.id[0]]][0] != test.value {
			t.Fatal(test, cost, n)
		}
	}
}

func TestA32SignedClosest(t *testing.T) {
	r := rand.New(rand.NewPCG(20261228, 103))
	for _, width := range []int{9, 12, 29, 32, 33, 64, 128} {
		ids := make([]byte, width)
		for j, v := range r.Perm(128)[:width] {
			ids[j] = byte(v)
		}
		q := min(768, 1<<min(width, 10))
		var rows []peelMask
		for i := range q {
			var x peelMask
			for j, id := range ids {
				if j < 10 && i>>j&1 != 0 || j >= 10 && i%8 == 0 && r.IntN(2) == 1 {
					x.set(int(id))
				}
			}
			for range 1 + r.IntN(4) {
				rows = append(rows, x)
			}
		}
		r.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
		s := hotBook{id: make([]uint16, len(rows))}
		cost, n := s.chargeA32(rows, ids, q, A32Signed)
		sum, events := 0, 0
		for _, u := range s.order[256:q] {
			x := s.words[u]
			best, edits := 1<<20, 0
			var chosen uint16
			for _, v := range s.order[:256] {
				y := s.words[v]
				pos, neg := 0, 0
				for _, b := range ids {
					if x.bit(int(b)) > y.bit(int(b)) {
						pos++
					}
					if x.bit(int(b)) < y.bit(int(b)) {
						neg++
					}
				}
				if fee := 13*pos + 17*neg; fee < best {
					best, edits, chosen = fee, pos+neg, v
				}
			}
			if chosen != s.nearest[u] {
				t.Fatal("tie", width, u, chosen, s.nearest[u])
			}
			sum += best * int(s.count[u])
			events += edits * int(s.count[u])
		}
		if cost != sum || n != events {
			t.Fatal("price", width, cost, n, sum, events)
		}
	}
}

func TestA32Product(t *testing.T) {
	const k = 128
	rng := rand.New(rand.NewPCG(20261228, 154))
	var cheaper, repairs int
	for _, m := range []int{1, 500, 2053, 8192, 16384} {
		a := make([]int8, m*k)
		for i := range m {
			for h := range 4 {
				x := rng.Uint32()
				for j := range 8 {
					a[i*k+32*h+4*j] = int8(x >> j & 1)
					a[i*k+32*h+4*j+3] = int8(x >> j & 1)
				}
				if (i+h)%37 == 0 {
					a[i*k+32*h+3+4*rng.IntN(8)] ^= 1
				}
			}
		}
		before := slices.Clone(a)
		last := 1 << 30
		for _, rule := range []A32Rule{A32Clean, A32Hamming, A32Signed} {
			for _, limit := range []int{1, 0} {
				p, inf, err := PackA32(a, m, k, limit, rule)
				if err != nil || !slices.Equal(before, a) || inf.Fee < inf.Lower || inf.Count != p.base.Groups() {
					t.Fatal(m, limit, rule, err)
				}
				if limit == 0 {
					if inf.Lower != inf.Fee || inf.Fee > last {
						t.Fatal("monotonicity", inf, last)
					}
					if rule == A32Signed && inf.Fee < last {
						cheaper++
					}
					last = inf.Fee
				}
				fee := 0
				for _, v := range inf.Repair {
					fee += v
				}
				if len(p.fix) > 0 {
					repairs++
					pos := int(p.fix[0])
					if rule == A32Clean || 13*pos+17*(p.Corrections()-pos) != fee || cap(p.fix) != len(p.fix) {
						t.Fatal("events", fee)
					}
				} else if fee != 0 {
					t.Fatal("missing events", fee)
				}
				checkVoteProduct(t, p, before, m, k, int(rule))
			}
		}
	}
	if repairs == 0 || cheaper == 0 {
		t.Fatal("fixture", repairs, cheaper)
	}
}

func TestA32Invalid(t *testing.T) {
	a := make([]int8, 8)
	for _, x := range []struct {
		m, k, budget int
		rule         A32Rule
	}{
		{1, 8, 1, 3}, {1, 8, -1, 1}, {-1, 8, 1, 0}, {16385, 8, 0, 0}, {1, 9, 1, 2}, {0, 0, 0, 1},
	} {
		if _, _, err := PackA32(a, x.m, x.k, x.budget, x.rule); err != ErrShape {
			t.Fatal(x, err)
		}
	}
	a[7] = -1
	if _, _, err := PackA32(a, 1, 8, 0, A32Signed); err != ErrShape {
		t.Fatal(err)
	}
}
