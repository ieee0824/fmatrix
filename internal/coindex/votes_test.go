package coindex

import (
	"math/rand/v2"
	"testing"
)

type voteExpected struct{ q, e, tail, fee int }

// This oracle works only on the test's short intervals (<=32 bits).
// Independently project every core and count ones and zeros literally.
func directVote(words []uint32, start, end, d int, flat bool) (int, int) {
	a, b := start, end
	if d < 0 {
		a -= d
	} else {
		b -= d
	}
	mask := (uint32(1) << b) - (uint32(1) << a)
	keys := map[uint32]bool{}
	target := map[uint32][4][2]int{}
	for _, word := range words {
		key := word & mask
		keys[key] = true
		if flat {
			key = 0
		}
		bins := target[key]
		k := 0
		for j := start; j < end; j++ {
			if j < a || j >= b {
				bins[k][word>>j&1]++
				k++
			}
		}
		target[key] = bins
	}
	e := 0
	for _, bins := range target {
		for _, values := range bins {
			e += min(values[0], values[1])
		}
	}
	return len(keys), e
}

func voteExpectedEdges(words []uint32, n int, mode VoteMode) [33][33]voteExpected {
	var expected [33][33]voteExpected
	for end := 1; end <= n; end++ {
		for start := range end {
			for _, d := range []int{0, 1, -1, 2, -2, 3, -3, 4, -4} {
				if (d != 0 && mode == VotesPrice) || (mode == VotesSingle && d != 0 && d != 1) ||
					(d < 0 && mode < VotesLeft4) || (d > 0 && mode == VotesLeft4) || d >= end-start || -d >= end-start {
					continue
				}
				q, e := directVote(words, start, end, d, mode == VotesFlat4)
				if q > 256 {
					continue
				}
				fee := (12*((end-start+7)/8)+1)*q + mode.penalty()*e
				if best := expected[start][end]; best.q == 0 || fee < best.fee {
					expected[start][end] = voteExpected{q, e, d, fee}
				}
			}
		}
	}
	return expected
}

func checkVoteShort(t *testing.T, words []uint32, n int, ids []byte) {
	t.Helper()
	m := len(words)
	packed := make([]byte, m*16)
	for i, x := range words {
		for j, id := range ids {
			packed[int(id/8)*m+i] |= byte(x>>j&1) << (id & 7)
		}
	}
	var rev [32]byte
	for j, x := range ids {
		rev[n-1-j] = x
	}
	for mode := VotesPrice; mode <= VotesUpper; mode++ {
		expected := voteExpectedEdges(words, n, mode)
		var v voteEdges
		rank := make([]byte, m)
		if mode != VotesLeft4 {
			v.scan(packed, rank, ids, mode, false)
		}
		if mode >= VotesLeft4 {
			v.scan(packed, rank, rev[:n], mode, true)
		}
		for j := 1; j <= n; j++ {
			for i := range j {
				want := expected[i][j]
				value := v[voteIndex(i, j)]
				part := voteDecode(i, j, mode.penalty(), value)
				got := voteExpected{part.Q, part.Errors, part.Tail, int(value >> 11)}
				if value == 0 {
					got = voteExpected{}
				}
				if want != got {
					t.Fatalf("mode=%d m=%d [%d,%d) want=%+v got=%+v", mode, m, i, j, want, got)
				}
			}
		}
		p, ok := PlanVotes(packed, m, ids, mode)
		if !ok {
			t.Fatal("shape")
		}
		// Increasing cut masks settle the last-interval tie in the
		// opposite direction from the planner's iteration over starts.
		best := VotePlan{Fee: 1 << 30}
		for mask := 0; mask < 1<<(n-1); mask++ {
			start := 0
			plan := VotePlan{}
			for end := 1; end <= n; end++ {
				if end < n && mask>>(end-1)&1 == 0 {
					continue
				}
				e := expected[start][end]
				if e.q == 0 {
					break
				}
				plan.Parts[plan.Count] = VotePart{Interval{start, end, e.q}, e.tail, e.e}
				plan.Count++
				start = end
				plan.Fee += 6*m + e.fee
				plan.Errors += e.e
			}
			if start == n && (plan.Fee < best.Fee || plan.Fee == best.Fee && plan.Count < best.Count) {
				best = plan
			}
		}
		if p != best {
			t.Fatalf("mode=%d want=%+v got=%+v", mode, best, p)
		}
	}
}

func TestVotesCores(t *testing.T) {
	rng := rand.New(rand.NewPCG(20261228, 45))
	for _, m := range []int{1, 2, 21, 256, 257, 512, 1031} {
		ids := make([]byte, 13)
		for j, x := range rng.Perm(128)[:len(ids)] {
			ids[j] = byte(x)
		}
		words := make([]uint32, m)
		for i := range words {
			words[i] = rng.Uint32() & 8191
		}
		checkVoteShort(t, words, len(ids), ids)
		if m == 512 {
			for i := range words {
				words[i] = uint32(i|i<<9) & 8191
			}
			checkVoteShort(t, words, len(ids), ids)
		}
	}
}

func TestVotesBounds(t *testing.T) {
	for _, m := range []int{1, 16384} {
		packed := make([]byte, m*16)
		ids := make([]byte, 128)
		for j := range ids {
			ids[j] = byte(j)
			for i := range m {
				packed[(j/8)*m+i] |= byte(i>>(j%13)&1) << (j & 7)
			}
		}
		for mode := VotesPrice; mode <= VotesUpper; mode++ {
			p, ok := PlanVotes(packed, m, ids, mode)
			if !ok || p.Count < 1 || p.Count > 16 || p.Errors != 0 {
				t.Fatal(p, ok)
			}
		}
	}
	for _, s := range []struct {
		m    int
		ids  []byte
		mode VoteMode
	}{
		{0, []byte{0}, VotesBoth4}, {1, []byte{128}, 0}, {1, nil, 0}, {1, []byte{0, 0}, 0}, {3, []byte{1}, 0},
		{1, []byte{16}, 0}, {1, []byte{0}, VotesUpper + 1}, {16385, []byte{0}, 0},
	} {
		if _, ok := PlanVotes([]byte{0, 1}, s.m, s.ids, s.mode); ok {
			t.Fatal(s)
		}
	}
	var edges voteEdges
	errors := [4]int{8192, 8192, 8192, 8192}
	for q := 1; q <= 256; q++ {
		edges.offer(0, 124, q, 48, 4, false, &errors)
		got := voteDecode(0, 128, 48, edges[voteIndex(0, 128)])
		if got.Q != q || got.Errors != 32768 || got.Tail != 4 {
			t.Fatal(got)
		}
		clear(edges[:])
	}
}
