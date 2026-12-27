package coindex

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Intentionally retain literal strings for projections. This reference
// never updates pair ranks, uses no failed-extension cache, and tests
// all third groups, even when the score would lose the tie.
func referenceMerge(data []byte, n int, mode MergeRule) WidePlan {
	m := len(data) / n
	cache := map[uint16]uint16{}
	count := func(mask uint16) uint16 {
		if q := cache[mask]; q != 0 {
			return q
		}
		seen := map[[16]byte]struct{}{}
		for i := range m {
			var k [16]byte
			for s := mask; s != 0; s &= s - 1 {
				j := bits.TrailingZeros16(s)
				k[j] = data[i*n+j]
			}
			seen[k] = struct{}{}
			if len(seen) > 256 {
				break
			}
		}
		q := uint16(len(seen))
		cache[mask] = q
		return q
	}
	fee := func(s uint16) int { return 6*m + (12*bits.OnesCount16(s)+1)*int(count(s)) }
	groups := make([]uint16, n)
	for i := range n {
		groups[i] = 1 << i
	}
	for {
		a, b, score := -1, -1, 0
		preferred := false
		for i, x := range groups {
			for j := i + 1; j < len(groups); j++ {
				y := groups[j]
				if count(x|y) > 256 {
					continue
				}
				gain := fee(x) + fee(y) - fee(x|y)
				if gain <= 0 {
					continue
				}
				priority := mode == MergeGain || bits.OnesCount16(x|y) > 2
				if !priority {
					for k, z := range groups {
						if k == i || k == j {
							continue
						}
						if mode == MergeGuard && count(x|y|z) <= 256 || mode == MergeGraph && count(x|z) <= 256 && count(y|z) <= 256 {
							priority = true
							break
						}
					}
				}
				if priority && !preferred || priority == preferred && gain > score {
					a, b, score, preferred = i, j, gain, priority
				}
			}
		}
		if a < 0 {
			break
		}
		groups[a] |= groups[b]
		groups = slices.Delete(groups, b, b+1)
	}
	var out WidePlan
	out.Count = len(groups)
	for i, g := range groups {
		out.Parts[i] = WidePart{g, count(g)}
	}
	return out
}

func TestMergeReference(t *testing.T) {
	rng := rand.New(rand.NewPCG(210, 161))
	for pass := range 90 {
		n := 1 + rng.IntN(16)
		m := []int{1, 13, 256, 257, 503, 1112, 2009}[pass%7]
		rows := make([]byte, m*n)
		for j := range n {
			q := []int{1, 2, 3, 4, 6, 11, 15, 16, 17, 31, 255, 256}[rng.IntN(12)]
			shift := byte(rng.Uint32())
			parent := rng.IntN(j + 1)
			for i := range m {
				v := byte(rng.IntN(q))
				if j > 0 && (pass%4) == 0 && parent != j {
					v = rows[i*n+parent]
				}
				rows[i*n+j] = v + shift
			}
		}
		before := slices.Clone(rows)
		for _, mode := range []MergeRule{MergeGain, MergeGraph, MergeGuard} {
			got, ok := MergeWide(rows, n, mode)
			want := referenceMerge(rows, n, mode)
			if !ok || got != want || !slices.Equal(rows, before) {
				t.Fatalf("pass %d n=%d m=%d mode=%d got %+v want %+v", pass, n, m, mode, got, want)
			}
		}
	}
}

func TestMergeBoundary(t *testing.T) {
	var s mergeState
	a, b := make([]byte, 257), make([]byte, 257)
	for i := range a {
		a[i] = byte(255 - i/256)
		b[i] = byte(255 - i)
	}
	for range 3 {
		for _, v := range []int{257, 256, 255, 1} {
			if q := s.count(a[:v], b[:v]); int(q) != v || s.seen != [2048]uint32{} {
				t.Fatal(q, v)
			}
		}
	}
	s.cols[0], s.cols[1], s.tmp = a[:256], b[:256], make([]byte, 256)
	s.labelPair(0, 1)
	for i, x := range s.tmp {
		if int(x) != i {
			t.Fatalf("wrong rank %d at %d", x, i)
		}
	}
	for _, c := range []struct {
		rows []byte
		n    int
		rule MergeRule
	}{
		{nil, 1, MergeGain}, {a, 0, MergeGain}, {a, 17, MergeGraph}, {a, 2, MergeGuard}, {a, 1, 3},
	} {
		if _, ok := MergeWide(c.rows, c.n, c.rule); ok {
			t.Fatal("accepted invalid input")
		}
	}
}

func TestMergeTrapAndReversal(t *testing.T) {
	var rows []byte
	for x := range 11 {
		for y := range 11 {
			for z := range 11 {
				for u := range 4 {
					for i := range 8 {
						a, b := (x+i*z)%11, (y+i*z)%11
						if i == 7 {
							a += 11 * (u & 1)
							b += 11 * (u >> 1)
						}
						rows = append(rows, byte(a), byte(b))
					}
				}
			}
		}
	}
	for mode, want := range []int{9, 9, 2} {
		p, ok := MergeWide(rows, 16, MergeRule(mode))
		if !ok || p.Count != want {
			t.Fatal(mode, p)
		}
		if want == 2 && (p.Parts[0] != (WidePart{0x5555, 242}) || p.Parts[1] != (WidePart{0xaaaa, 242})) {
			t.Fatal(p)
		}
	}
	var reverse []byte
	for range 2 {
		for x := range 4 {
			for y := range 4 {
				for z := range 17 {
					for k := range 3 {
						reverse = append(reverse, byte(x), byte(y), byte(z), byte(z+k*17))
					}
				}
			}
		}
	}
	for mode, mask := range []uint16{3, 3, 13} {
		p, ok := MergeWide(reverse, 4, MergeRule(mode))
		if !ok || p.Count != 2 || p.Parts[0].Mask != mask {
			t.Fatal(mode, p)
		}
	}
}
