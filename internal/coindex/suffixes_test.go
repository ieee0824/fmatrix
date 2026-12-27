package coindex

import (
	"math/rand/v2"
	"testing"
)

// Direct oracle. This materializes whole bit strings and does not retain
// the running order, the longest width or the delayed row ranks.
func checkSuffixSupport(t *testing.T, packed []byte, m int, ids []byte) [129][129]int {
	t.Helper()
	var all [129][129]int
	var q [129]uint16
	s := suffixIndex{rank: make([]byte, m), classes: 1}
	prev := ids[0]
	words := make([][16]byte, m)
	distinct := make(map[[16]byte]int)
	for j, cur := range ids {
		s.extend(packed[int(prev/8)*m:], packed[int(cur/8)*m:], prev&7, cur&7, &q)
		prev = cur
		clear(words)
		width := 0
		for w := 1; w <= j+1; w++ {
			clear(distinct)
			pos := ids[j+1-w]
			for i := range m {
				words[i][(w-1)/8] |= ((packed[int(pos/8)*m+i] >> (pos & 7)) & 1) << ((w - 1) & 7)
				distinct[words[i]] = 0
			}
			if len(distinct) > 256 {
				break
			}
			if w > s.width || int(q[w]) != len(distinct) {
				t.Fatalf("prefix=%d width=%d got=%d max=%d want=%d", j+1, w, q[w], s.width, len(distinct))
			}
			all[j+1-w][j+1] = len(distinct)
			width = w
		}
		if width != s.width || s.classes != all[j+1-width][j+1] {
			t.Fatalf("truncation prefix=%d got=%d/%d want=%d/%d", j+1, s.width, s.classes, width, all[j+1-width][j+1])
		}
		// Confirm remap reconstructs exactly the retained equality relation.
		owners := make(map[byte][16]byte)
		for i, v := range s.rank {
			u := s.remap[2*int(v)+int(packed[int(cur/8)*m+i]>>(cur&7)&1)]
			var word [16]byte
			for d := range width {
				id := ids[j-d]
				word[d/8] |= (packed[int(id/8)*m+i] >> (id & 7) & 1) << (d & 7)
			}
			if old, ok := owners[u]; ok && old != word {
				t.Fatal("merged distinct suffixes")
			}
			owners[u] = word
		}
		if len(owners) != s.classes {
			t.Fatal("redundant rank")
		}
	}
	return all
}

func checkSuffixOpt(t *testing.T, data []byte, m int, ids []byte) {
	t.Helper()
	cost := checkSuffixSupport(t, data, m, ids)
	n := len(ids)
	for _, step := range []int{1, 8} {
		if n%step != 0 {
			continue
		}
		// Enumerate all cut masks. Among ties, the smaller mask has a
		// longer rightmost differing interval.
		best := SuffixPlan{Count: MaxGroups + 1}
		for mask := 0; mask < 1<<(n/step-1); mask++ {
			p := SuffixPlan{}
			start := 0
			for end := step; end <= n; end += step {
				if end < n && mask>>(end/step-1)&1 == 0 {
					continue
				}
				q := cost[start][end]
				if q == 0 {
					break
				}
				p.Parts[p.Count] = Interval{start, end, q}
				p.Count++
				p.Fee += (12*((end-start+7)/8) + 1) * q
				start = end
			}
			if start == n && (p.Count < best.Count || p.Count == best.Count && p.Fee < best.Fee) {
				best = p
			}
		}
		got, ok := PlanSuffixes(data, m, ids, step, false)
		if !ok || got != best {
			t.Fatalf("want=%+v got=%+v", best, got)
		}
		g, ok := PlanSuffixes(data, m, ids, step, true)
		if !ok || g.Count != best.Count || g.Fee < best.Fee {
			t.Fatal("invalid greedy bound")
		}
		for _, v := range g.Parts[:g.Count] {
			if v.Start >= step && cost[v.Start-step][v.End] != 0 {
				t.Fatal("not longest")
			}
		}
	}
}

func TestSuffixes(t *testing.T) {
	r := rand.New(rand.NewPCG(20261228, 32))
	for _, m := range []int{1, 7, 255, 256, 257, 412, 512, 1103} {
		packed := make([]byte, 2*m)
		for i := range m {
			packed[i], packed[m+i] = byte(i), byte(i>>8)
		}
		ids := make([]byte, 16)
		for i := range ids {
			ids[i] = byte(i)
		}
		checkSuffixOpt(t, packed, m, ids)
		for i := range packed {
			packed[i] = byte(r.Uint32())
		}
		r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		checkSuffixOpt(t, packed, m, ids)
		checkSuffixOpt(t, packed, m, ids[:11])
	}
}

func TestSuffixesWide(t *testing.T) {
	var ids [128]byte
	const m = 512
	p := make([]byte, m*16)
	for j := range ids {
		ids[j] = byte(j)
		for i := range m {
			// A periodic 9-bit sequence forces repeated 256 -> 512 ->
			// 256 transitions with eight bits of common overlap.
			p[(j/8)*m+i] |= byte((i>>(j%9))&1) << (j & 7)
		}
	}
	checkSuffixSupport(t, p, m, ids[:])
	plan, ok := PlanSuffixes(p, m, ids[:], 1, false)
	if !ok || plan.Count != 16 || plan.Fee != 16*13*256 {
		t.Fatal(plan)
	}
	// A single bit very far from the other eight forces the maximum
	// width to shrink at the end, including a tie at a nonzero gap.
	clear(p)
	for i := range m {
		p[12*m+i] = byte(i&1) << 1
		p[14*m+i] = byte(i>>1) << 1
		p[15*m+i] = byte(i>>8) << 7
	}
	checkSuffixSupport(t, p, m, ids[:])
	for i := range m {
		p[15*m+i] = 0
	}
	plan, ok = PlanSuffixes(p, m, ids[:], 1, false)
	if !ok || plan.Count != 1 || plan.Parts[0] != (Interval{0, 128, 256}) {
		t.Fatal(plan)
	}
}

func TestInvalidSuffixes(t *testing.T) {
	for _, v := range []struct {
		m    int
		ids  []byte
		step int
	}{
		{0, []byte{0}, 1}, {-1, []byte{0}, 1}, {3, []byte{0}, 1}, {1, nil, 1}, {1, []byte{16}, 1},
		{1, []byte{255}, 1}, {1, []byte{0, 0}, 1}, {1, []byte{0}, 8}, {1, []byte{0}, 0}, {1, []byte{1}, 2},
	} {
		if _, ok := PlanSuffixes([]byte{0, 1}, v.m, v.ids, v.step, false); ok {
			t.Fatal(v)
		}
	}
}
