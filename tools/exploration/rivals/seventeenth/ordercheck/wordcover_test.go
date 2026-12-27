package main

import (
	"math/bits"
	"os"
	"strings"
	"testing"
)

// One byte per distinct formal difference. The high bit negates it.
// Neither a numerical sum nor a change of combinatorial coordinates is
// used to match two differences.
type coverWord [4]string

func coverOrbit(w string) coverWord {
	var orbit coverWord
	for op := range orbit {
		b := []byte(w)
		for i := range b {
			j := i
			if op&1 != 0 {
				j = len(b) - 1 - i
			}
			b[i] = w[j] ^ byte((op>>1)<<7)
		}
		orbit[op] = string(b)
	}
	return orbit
}

func coverDifferences(n, a int) coverWord {
	type step struct{ add, remove int }
	ids := make(map[step]byte)
	var d []byte
	prev := -1
	for mask := 0; mask < 1<<n; mask++ {
		if bits.OnesCount(uint(mask)) != a {
			continue
		}
		if prev >= 0 {
			x := step{mask &^ prev, prev &^ mask}
			id, ok := ids[x]
			if !ok {
				if len(ids) >= 128 {
					panic("too many difference symbols for the small oracle")
				}
				// The highest changed bit always enters, so a step
				// and its negative cannot both occur in this scan.
				id = byte(len(ids))
				ids[x] = id
			}
			d = append(d, id)
		}
		prev = mask
	}
	return coverOrbit(string(d))
}

// A fragment of rows [l,r) requires the differences [l,r-1). Reversing
// the table scan reverses AND negates its word. Either sign is legal,
// hence the independent choices of reversal and negation.
func (w coverWord) fragment(l, r int) coverWord {
	var f coverWord
	for op, s := range w {
		if op&1 == 0 {
			f[op] = s[l : r-1]
		} else {
			f[op] = s[len(s)-r+1 : len(s)-l]
		}
	}
	return f
}

func coverOverlap(x, y string) int {
	for k := min(len(x), len(y)); k > 0; k-- {
		if x[len(x)-k:] == y[:k] {
			return k
		}
	}
	return 0
}

// A common superstring of the required difference words gives a table
// by prefix sums from zero. A separate constant for each output fragment
// cancels the absolute value at its start. Conversely, differencing a
// legal static table gives such a superstring. Singletons need no table.
// The scratch slice is reused over partitions and need not be cleared.
func coverSCS(input []coverWord, dp []int) int {
	var kept [8]coverWord
	count, total := 0, 0
next:
	for i, x := range input {
		if len(x[0]) == 0 {
			continue
		}
		for j, y := range input {
			if len(y[0]) < len(x[0]) || len(y[0]) == len(x[0]) && j >= i {
				continue
			}
			for _, s := range y {
				if strings.Contains(s, x[0]) {
					continue next
				}
			}
		}
		kept[count] = x
		count++
		total += len(x[0])
	}
	if count == 0 {
		return 0
	}
	if count == 1 {
		return total + 1
	}

	// No remaining word can be inside another, in any orientation.
	// Ordering their occurrences by start also orders their ends.
	// Maximize saved symbols over permutations and all four orientations.
	var overlap [32][32]int
	width := 4 * count
	for i := 0; i < width; i++ {
		for j := 0; j < width; j++ {
			if i/4 != j/4 {
				overlap[i][j] = coverOverlap(kept[i/4][i%4], kept[j/4][j%4])
			}
		}
	}
	best := 0
	for mask := 1; mask < 1<<count; mask++ {
		for ends := mask; ends != 0; ends &= ends - 1 {
			v := bits.TrailingZeros(uint(ends))
			prev := mask &^ (1 << v)
			for j := 4 * v; j < 4*v+4; j++ {
				saved := 0
				for src := prev; src != 0; src &= src - 1 {
					i := 4 * bits.TrailingZeros(uint(src))
					for k := i; k < i+4; k++ {
						saved = max(saved, dp[prev*width+k]+overlap[k][j])
					}
				}
				dp[mask*width+j] = saved
				if mask == (1<<count)-1 {
					best = max(best, saved)
				}
			}
		}
	}
	return total - best + 1
}

// Every cut between consecutive output rows is allowed. Splitting any
// one fragment keeps a legal table, so exactly r nonempty pieces suffice
// to check the optimum with at most r pieces, provided r <= m.
func coverAnyCuts(word coverWord, r int, dp []int) (cost, partitions, solved int) {
	m := len(word[0]) + 1
	if r >= m {
		return 0, 1, 1
	}
	cost = m + 1
	var pieces [8]coverWord
	var walk func(int, int, int)
	walk = func(l, depth, longest int) {
		if depth+1 == r {
			partitions++
			// A single contiguous read already needs this many
			// words. Only prune after counting the partition.
			if max(longest, m-l) >= cost {
				return
			}
			pieces[depth] = word.fragment(l, m)
			cost = min(cost, coverSCS(pieces[:r], dp))
			solved++
			return
		}
		for h := l + 1; h <= m-(r-depth-1); h++ {
			pieces[depth] = word.fragment(l, h)
			walk(h, depth+1, max(longest, h-l))
		}
	}
	walk(0, 0, 0)
	return cost, partitions, solved
}

func coverChoose(n, k int) int {
	if k < 0 || k > n {
		return 0
	}
	x := 1
	for i := 1; i <= k; i++ {
		x = x * (n - i + 1) / i
	}
	return x
}

// Expected values only. The independent search above has no Pascal
// subdivision, overlap bound, or candidate table built from low layers.
func coverClaim(n, a, r int) int {
	m := coverChoose(n, a)
	if r >= m {
		return 0
	}
	if a == 1 {
		return m - r + 1
	}
	if r == 1 {
		return m
	}
	if n == 2*a {
		if r == 8 {
			return coverClaim(n-1, a-1, 4)
		}
		return m/2 - (r/2-1)*coverChoose(n-3, a-1)
	}
	b := coverChoose(n-2, a-1)
	e := coverChoose(n-3, a-1)
	f := coverChoose(n-4, a-1)
	g := coverChoose(n-3, a-2)
	if r == 2 {
		return m - b
	}
	if n == 2*a+1 {
		if r == 3 {
			return m - 2*b
		}
		return coverChoose(n-1, a-1) - g
	}
	if r == 3 {
		return m - b - e
	}
	if n == 2*a+2 {
		return m - b - 2*e
	}
	return m - b - e - max(f, g)
}

func TestWordCoverDirections(t *testing.T) {
	// These pieces require all six distinct symbols. In particular, the
	// third one must be negated, and the second can be read backwards.
	w := []coverWord{
		coverOrbit("abc"), coverOrbit("fed"), coverOrbit("\xe3\xe4\xe5"),
		coverOrbit("ba"), coverOrbit(""), coverOrbit("cba"),
	}
	dp := make([]int, 32<<8)
	if got := coverSCS(w, dp); got != 7 {
		t.Fatal("oriented SCS", got)
	}
	if got := coverSCS(w[4:5], dp); got != 0 {
		t.Fatal("singleton", got)
	}
}

func TestWordCoverAllCuts(t *testing.T) {
	full := os.Getenv("FMATRIX_ORDER") == "full"
	limit := 8
	if full {
		limit = 9
	}
	dp := make([]int, 32<<8)
	cases, cuts, solved := 0, 0, 0
	for n := 2; n <= limit; n++ {
		for a := 1; 2*a <= n; a++ {
			word := coverDifferences(n, a)
			m := coverChoose(n, a)
			if len(word[0]) != m-1 {
				t.Fatal("row count", n, a, len(word[0])+1, m)
			}
			last := 4
			if full && n == 2*a && n <= 6 {
				last = 8
			}
			for r := 1; r <= last; r++ {
				got, checked, exact := coverAnyCuts(word, r, dp)
				expected := coverClaim(n, a, r)
				if got != expected {
					t.Fatalf("n=%d a=%d r=%d got %d want %d", n, a, r, got, expected)
				}
				if checked != coverChoose(m-1, min(m, r)-1) {
					t.Fatal("partition count", n, a, r, checked)
				}
				if n == 8 && a == 3 && r == 4 {
					if got != 21 || checked != 26235 {
						t.Fatal("2a+2 boundary", got, checked)
					}
					t.Log("8 columns, weight 3, 4 reads: words, partitions, SCS", got, checked, exact)
				}
				cases++
				cuts += checked
				solved += exact
			}
		}
	}
	t.Log("word cover cases, partitions, SCS", cases, cuts, solved)
}
