package coindex

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestWideCells(t *testing.T) {
	for q := 1; q <= 256; q++ {
		for cap := q; cap <= 256; cap++ {
			w := label(q, cap)
			if w == 0 || support(w) != q || ceiling(w) != cap {
				t.Fatal(q, cap, w)
			}
		}
	}
}

func TestWideRewind(t *testing.T) {
	// Visit every position of the child count's 8-bit domain, including
	// the key ffff, then force the first rejected word after repeats.
	rows := make([]byte, 514)
	rank := make([]byte, len(rows))
	for i := range rank {
		rows[i] = byte(i)
		rank[i] = 255
	}
	rank[513] = 0
	old := slices.Clone(rank)
	s := wide{wideCore: wideCore{n: 1, m: len(rows), rows: rows, rank: rank}}
	for cap := 1; cap <= 256; cap++ {
		q, n := s.refine(0, 0, cap)
		if q != 0 || n != cap && !(n == 513 && cap == 256) {
			t.Fatal(q, n, cap)
		}
		for i, v := range rank[:n] {
			if v != byte(i) {
				t.Fatal("noncanonical rank", i, v)
			}
			rank[i] = s.undo[0][v]
		}
		if !slices.Equal(rank, old) {
			t.Fatal("incomplete rollback")
		}
	}
}

// Enumerate restricted growth strings. Score from whole row tuples and
// compare the actual lists of members without using the planner's masks
// as a tie breaker.
func wideDirect(rows []byte, n, limit int, mode Objective) WidePlan {
	m := len(rows) / n
	q := make([]int, 1<<n)
	for mask := 1; mask < len(q); mask++ {
		if bits.OnesCount(uint(mask)) > limit {
			continue
		}
		distinct := map[[8]byte]bool{}
		for i := range m {
			var word [8]byte
			for j := range n {
				if mask>>j&1 != 0 {
					word[j] = rows[i*n+j]
				}
			}
			distinct[word] = true
		}
		q[mask] = len(distinct)
	}
	best := int64(1 << 62)
	var saved []int
	var res WidePlan
	var parts [8]int
	var search func(int, int)
	search = func(next, k int) {
		if next == n {
			var tie []int
			var total int64
			for _, v := range parts[:k] {
				width := bits.OnesCount(uint(v))
				tie = append(tie, width)
				for j := range n {
					if v>>j&1 != 0 {
						tie = append(tie, j)
					}
				}
				if mode == Storage {
					total += int64(m + 4 + (8+width)*q[v])
				} else {
					total += int64(6*m + (12*width+1)*q[v])
				}
			}
			if total < best || total == best && slices.Compare(tie, saved) < 0 {
				best, saved = total, tie
				res = WidePlan{Count: k}
				for i, x := range parts[:k] {
					res.Parts[i] = WidePart{uint16(x), uint16(q[x])}
				}
			}
			return
		}
		for i := 0; i <= k; i++ {
			old := parts[i]
			value := old | 1<<next
			if q[value] < 1 || q[value] > 256 {
				continue
			}
			parts[i] = value
			search(next+1, max(k, i+1))
			parts[i] = old
		}
	}
	search(0, 0)
	return res
}

func TestWideDirect(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 22))
	for n := 1; n <= 8; n++ {
		for _, m := range []int{1, 2, 17, 257, 289} {
			rows := make([]byte, n*m)
			for i := range m {
				for j := range n {
					rows[i*n+j] = byte(rng.IntN([]int{1, 2, 7, 256, 3}[j%5]))
				}
			}
			old := slices.Clone(rows)
			for _, limit := range []int{1, 2, 3, 4, 16} {
				for _, mode := range []Objective{Operations, Storage} {
					p, stats, ok := SolveWide(rows, n, limit, mode)
					want := wideDirect(rows, n, limit, mode)
					alt, tally, scanned, valid := SolveWideSplit(rows, n, limit, mode)
					if !valid || alt != want || tally.Visited > stats.Visited || tally.Rewound > scanned || scanned > tally.Visited ||
						tally.Admitted != stats.Admitted || tally.Probed != stats.Probed || tally.RankBytes != m+255 {
						t.Fatal("rank inheritance", n, m, limit, mode, tally, stats)
					}
					if !ok || p != want || !slices.Equal(old, rows) || stats.Rewound > stats.Visited ||
						stats.Visited-stats.Rewound != uint64(stats.Probed-stats.Admitted) ||
						stats.Admitted < n || stats.States > (1<<(n-1))+1 {
						t.Fatal(n, m, limit, mode, p, want, stats)
					}
				}
			}
		}
	}
}

func TestWideTieAndInvalid(t *testing.T) {
	for _, arg := range [][3]int{{1, 0, 3}, {1, 17, 2}, {0, 4, 1}, {1, 4, 0}, {1, 4, 17}, {6, 4, 1}} {
		if _, _, ok := SolveWide(make([]byte, arg[0]), arg[1], arg[2], Storage); ok {
			t.Fatal(arg)
		}
	}
	if _, _, ok := SolveWide([]byte{0}, 1, 1, Lookups); ok {
		t.Fatal("invalid mode")
	}
	for _, n := range []int{9, 13, 16} {
		for _, cap := range []int{3, 4, 16} {
			p, _, ok := SolveWide(make([]byte, 3*n), n, cap, Operations)
			alt, _, _, valid := SolveWideSplit(make([]byte, 3*n), n, cap, Operations)
			if !valid || p != alt {
				t.Fatal("rank inheritance: tie")
			}
			// Identical columns have one word on every projection.
			k := (n + cap - 1) / cap
			if !ok || k != p.Count || p.Parts[0].Mask != uint16(1<<(n-(k-1)*cap)-1) {
				t.Fatal(n, cap, p)
			}
		}
	}
}
