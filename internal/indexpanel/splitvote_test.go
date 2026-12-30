//go:build !armprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

func splitSpan(basis []peelMask) map[peelMask]bool {
	words := make([]peelMask, 1, 1<<len(basis))
	for _, x := range basis {
		for _, y := range words {
			words = append(words, pairXor(x, y))
		}
	}
	full := make(map[peelMask]bool, len(words))
	for _, y := range words {
		full[y] = true
	}
	return full
}

func checkSplitSpan(t *testing.T, rows []peelMask, basis []peelMask, k, start, h int) {
	t.Helper()
	r := len(basis)
	orig := slices.Clone(rows)
	expected := splitSpan(basis)
	if len(expected) != 1<<r {
		t.Fatal("truth rank")
	}
	var p pairLabels
	for _, fast := range []bool{true, false} {
		if !p.splitLabels(rows, k, start, r, h, fast) {
			t.Fatal("selection", r, h, k, len(rows), start, fast)
		}
		actual := splitSpan(p.basis[:r])
		if len(actual) != len(expected) {
			t.Fatal("lost rank", r, h, k, start, fast)
		}
		for x := range expected {
			if !actual[x] {
				t.Fatal("wrong space", r, h, k, start, fast, x)
			}
		}
		if !slices.Equal(orig, rows) {
			t.Fatal("modified dictionary")
		}
	}
}

func TestSplitVoteNonuniform(t *testing.T) {
	g := rand.New(rand.NewPCG(66, 1))
	for r := 1; r <= 8; r++ {
		m := 1 << (r - 1)
		for task := range 128 {
			k := 8 * (1 + g.IntN(16))
			h := g.IntN(m)
			// The maximum allowable total budget of any r columns.
			s := (m - h - 1) / 2
			var caps [128]int
			if task%2 == 0 {
				for j := range k {
					caps[j] = s / r
				}
				for _, j := range g.Perm(k)[:s%r] {
					caps[j]++
				}
			} else {
				for range s {
					caps[g.IntN(k)]++
				}
			}
			var truth [8]peelMask
			var words [256]peelMask
			for j := range k {
				label := g.IntN(1 << r)
				// Delay one or several independent columns. Include repeated
				// and identically zero labels, and arbitrary cyclic starts.
				if j >= k-r {
					label = 1 << (j - (k - r))
				} else if task%3 == 0 {
					label &= 3
				}
				for i := range r {
					if (label>>i)&1 != 0 {
						truth[i].set(j)
					}
				}
				for u := range 2 * m {
					if bits.OnesCount(uint(label&u))&1 != 0 {
						words[u].set(j)
					}
				}
			}
			var rows []peelMask
			for _, u := range g.Perm(2 * m)[:2*m-h] {
				rows = append(rows, words[u])
			}
			if task%4 != 0 {
				// Some latent words occur many times. Noise is counted over
				// all received rows, before any deduplication.
				for range g.IntN(257 - len(rows)) {
					rows = append(rows, rows[g.IntN(len(rows))])
				}
			}
			for j, times := range caps[:k] {
				if times == 0 {
					continue
				}
				for _, u := range g.Perm(len(rows))[:times] {
					rows[u][j>>5] ^= 1 << (j & 31)
				}
			}
			g.Shuffle(len(rows), func(i, j int) { rows[i], rows[j] = rows[j], rows[i] })
			checkSplitSpan(t, rows, truth[:r], k, g.IntN(k), h)
		}
	}
}

// An explicit perfect matching of the 8-cube, with 16 edges in
// each direction. The xor of the indices of the set bits is s.
// Flip bit Ms, with M and I+M both invertible over GF(2).
func splitDirections(t *testing.T) [8][]int {
	var by [8][]int
	var used [256]bool
	for u := range 256 {
		if bits.OnesCount(uint(u))%2 == 0 {
			continue
		}
		s := 0
		for j := range 8 {
			if u&(1<<j) != 0 {
				s ^= j
			}
		}
		d := (s << 1) & 7
		if s&4 != 0 {
			d ^= 3
		}
		v := u ^ (1 << d)
		if used[v] || used[u] {
			t.Fatal("not disjoint")
		}
		used[v], used[u] = true, true
		by[d] = append(by[d], u)
	}
	for i, x := range by {
		if len(x) != 16 {
			t.Fatal("unbalanced", i)
		}
	}
	return by
}

func TestSplitVoteExactBoundary(t *testing.T) {
	dirs := splitDirections(t)
	var truth [8]peelMask
	for i := range truth {
		truth[i][0] = 1<<i | 256
	}
	for e := 0; e <= 8; e++ {
		// Model L appends the parity of the low 8 bits. Model R
		// requires even parity on those bits and leaves bit 8 free.
		h := 128 - 16*e
		var rows []peelMask
		var seenL, seenR, seenObs [512]bool
		var left, right [9]int
		add := func(l, r, x int) {
			if bits.OnesCount(uint(l))&1 != 0 || bits.OnesCount(uint(r&255))&1 != 0 ||
				seenL[l] || seenR[r] || seenObs[x] {
				t.Fatal("bad witness", e, l, r, x)
			}
			seenL[l], seenR[r], seenObs[x] = true, true, true
			for j := range 9 {
				left[j] += ((l ^ x) >> j) & 1
				right[j] += ((r ^ x) >> j) & 1
			}
			rows = append(rows, peelMask{uint32(x)})
		}
		for x := range 256 {
			if bits.OnesCount(uint(x))&1 == 0 {
				add(x, x, x)
			}
		}
		for j, edges := range dirs {
			for i, x := range edges[:2*e] {
				a, b := x|256, (x|256)^(1<<j)
				if i < e {
					add(a, b, a)
				} else {
					add(a, b, b)
				}
			}
		}
		for j := range 8 {
			if left[j] != e || right[j] != e {
				t.Fatal("error budgets")
			}
		}
		if left[8] != 0 || right[8] != 0 || len(rows) != 256-h {
			t.Fatal("boundary")
		}
		if e == 8 {
			continue
		}
		// A single extra clean word makes the strict inequality true
		// for L. The reconstruction must now be unambiguous.
		rows = append(rows, peelMask{uint32(dirs[0][2*e] | 256)})
		for first := range 16 {
			checkSplitSpan(t, rows, truth[:], 16, first, h-1)
		}
	}
}

func TestSplitVoteInvalid(t *testing.T) {
	var p pairLabels
	z := make([]peelMask, 257)
	for _, c := range []struct{ r, k, start, h, n int }{
		{8, 128, 0, 0, 256}, {9, 128, 0, 0, 256}, {0, 128, 0, 0, 256}, {8, 128, -1, 0, 256},
		{8, 128, 128, 0, 256}, {8, 128, 0, 128, 256}, {8, 128, 0, -1, 256}, {8, 128, 0, 0, 257},
		{8, 128, 0, 0, 121}, {8, 120, 0, 1, 0}, {8, 7, 0, 0, 256}, {8, 136, 0, 0, 256},
	} {
		if p.splitLabels(z[:c.n], c.k, c.start, c.r, c.h, true) {
			t.Fatal("accepted", c)
		}
	}
}

// An observed dictionary with no duplicates need not come from a
// dictionary of distinct words. If neither the coverage nor the noise
// bound is given, two different spaces can *each* pass its own bound.
func TestSplitVoteUnknownCoverage(t *testing.T) {
	var rows []peelMask
	var left, right [8]peelMask
	for i := range 8 {
		left[i][0] = 1<<i | 256
		right[i][0] = 1<<i | 128
	}
	right[7][0] = 256
	var counts [2][16]int
	var seen [2][512]bool
	observed := map[int]bool{}
	add := func(l, r, x int) {
		if bits.OnesCount(uint(l))&1 != 0 || bits.OnesCount(uint(r&255))&1 != 0 ||
			observed[x] {
			t.Fatal("bad witness", l, r, x)
		}
		observed[x] = true
		for i, truth := range [2]int{l, r} {
			seen[i][truth] = true
			for j := range 16 {
				counts[i][j] += ((truth ^ x) >> j) & 1
			}
		}
		rows = append(rows, peelMask{uint32(x)})
	}
	for x := range 256 {
		if bits.OnesCount(uint(x))&1 == 0 {
			add(x, x, x)
		}
	}
	for j, edges := range splitDirections(t) {
		for i, x := range edges[:9] {
			l, r := x|256, (x|256)^(1<<j)
			if i < 4 {
				add(l, r, r)
			} else {
				add(l, r, l)
			}
		}
	}
	// The left explanation repeats nine common words. For five of
	// them an extra bit keeps the observed words distinct as well.
	extra := 0
	for y := range 256 {
		if extra == 9 {
			break
		}
		if bits.OnesCount(uint(y))&1 != 0 || seen[1][y|256] {
			continue
		}
		x := y | 256
		if extra >= 4 {
			x = y | (1 << (9 + (extra-4)/4))
		}
		add(y, y|256, x)
		extra++
	}
	if len(rows) != 209 || len(observed) != 209 {
		t.Fatal("observations")
	}
	for i, h := range []int{56, 47} {
		n := 0
		for _, present := range seen[i] {
			if present {
				n++
			}
		}
		if n != 256-h || slices.Max(counts[i][:]) != 4+i || h+16*(4+i) >= 128 {
			t.Fatal("coverage or noise", n, counts[i])
		}
	}
	for start := range 16 {
		checkSplitSpan(t, rows, left[:], 16, start, 56)
		checkSplitSpan(t, rows, right[:], 16, start, 47)
	}
}
