//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

// Construct deliberately unordered CSC lists from explicit binary rows.
func cutTestColumns(rows []string, k int) ([]int, []int) {
	ptr := make([]int, k+1)
	var ids []int
	for j := range k {
		for i := range rows {
			g := (j + len(rows) - 1 - i) % len(rows)
			if rows[g][j] == '1' {
				ids = append(ids, g)
			}
		}
		ptr[j+1] = len(ids)
	}
	return ptr, ids
}

// Independently count the sets and their cardinalities by exact strings.
func cutTestScore(rows []string, i, j int) int64 {
	r, t := 0, 0
	seen := make(map[string]bool)
	for _, x := range rows {
		key := x[i:j]
		n := strings.Count(key, "1")
		if n == 0 {
			continue
		}
		r++
		if !seen[key] {
			seen[key] = true
			t += n
		}
	}
	return int64(r + 5*len(seen) + t)
}

type cutTestChoice struct {
	cost int64
	ends []int
}

func (a cutTestChoice) beats(b cutTestChoice) bool {
	if b.ends == nil || a.cost != b.cost {
		return b.ends == nil || a.cost < b.cost
	}
	if len(a.ends) != len(b.ends) {
		return len(a.ends) < len(b.ends)
	}
	for i := len(a.ends) - 1; i > 0; i-- {
		u, v := a.ends[i]-a.ends[i-1], b.ends[i]-b.ends[i-1]
		if u != v {
			return u > v
		}
	}
	return false
}

// Enumerate all subsets of the k-1 inner boundaries. No dynamic
// programming or incremental refinement is used by this oracle.
func checkCutSearch(t *testing.T, rows []string, k int) {
	t.Helper()
	ptr, ids := cutTestColumns(rows, k)
	var score [13][13]int64
	for i := range k {
		for j := i + 1; j <= k; j++ {
			score[i][j] = cutTestScore(rows, i, j)
		}
	}
	var best [13]cutTestChoice
	var ends [12]int
	for mask := 0; mask < 1<<(k-1); mask++ {
		a := cutTestChoice{ends: ends[:0]}
		last, longest := 0, 0
		for j := 1; j <= k; j++ {
			if j != k && mask>>(j-1)&1 == 0 {
				continue
			}
			a.ends = append(a.ends, j)
			a.cost += score[last][j]
			longest = max(longest, j-last)
			last = j
		}
		for limit := longest; limit <= k; limit++ {
			b := &best[limit]
			if a.beats(*b) {
				b.ends = append(b.ends[:0], a.ends...)
				b.cost = a.cost
			}
		}
	}
	for limit := 1; limit <= k; limit++ {
		got, n := cutSearch(ptr, ids, len(rows), limit)
		want := best[limit]
		if !slices.Equal(got, want.ends) || n != want.cost {
			t.Fatal(rows, limit, got, n, want)
		}
	}
}

func TestCutSearchExhaustive(t *testing.T) {
	inputs, partitions, searches := 0, 0, 0
	for m := 1; m <= 3; m++ {
		for k := 1; k <= 5; k++ {
			rows := make([]string, m)
			for data := 0; data < 1<<(m*k); data++ {
				for i := range rows {
					var row [5]byte
					for j := range k {
						row[j] = '0' + byte(data>>(i*k+j)&1)
					}
					rows[i] = string(row[:k])
				}
				checkCutSearch(t, rows, k)
				inputs++
				partitions += 1 << (k - 1)
				searches += k
			}
		}
	}
	if inputs != 38874 || partitions != 578646 || searches != 188526 {
		t.Fatal(inputs, partitions, searches)
	}
}

func TestCutSearchRandom(t *testing.T) {
	rnd := rand.New(rand.NewPCG(465, 306))
	for range 384 {
		k := 1 + rnd.IntN(12)
		rows := make([]string, 1+rnd.IntN(32))
		for i := range rows {
			if i > 0 && rnd.IntN(3) == 0 {
				rows[i] = rows[rnd.IntN(i)]
				continue
			}
			var row [12]byte
			for j := range k {
				row[j] = '0' + byte(rnd.IntN(2))
			}
			rows[i] = string(row[:k])
		}
		checkCutSearch(t, rows, k)
	}
}

func TestCutSearchGreedyTrap(t *testing.T) {
	rows := []string{"101", "111", "001", "010", "101"}
	if cutTestScore(rows, 0, 3) != 32 {
		t.Fatal("uncut cost")
	}
	for j := 1; j < 3; j++ {
		if cutTestScore(rows, 0, j)+cutTestScore(rows, j, 3) != 33 {
			t.Fatal("single cut", j)
		}
	}
	ptr, ids := cutTestColumns(rows, 3)
	got, n := cutSearch(ptr, ids, len(rows), 256)
	if n != 27 || !slices.Equal(got, []int{1, 2, 3}) {
		t.Fatal("both cuts", got, n)
	}
}

func TestCutSearchBoundary(t *testing.T) {
	if got, n := cutSearch([]int{0}, nil, 0, 256); len(got) != 0 || n != 0 {
		t.Fatal("zero width")
	}
	for _, width := range []int{256, 513} {
		for _, bit := range []string{"0", "1"} {
			s := strings.Repeat(bit, width)
			rows := []string{s, s, s}
			ptr, ids := cutTestColumns(rows, width)
			p0, i0 := slices.Clone(ptr), slices.Clone(ids)
			got, n := cutSearch(ptr, ids, len(rows), 256)
			want := []int{256}
			if width == 513 {
				want = []int{1, 257, 513}
			}
			cost := int64(0)
			if bit == "1" {
				cost = int64(width + 8*len(want))
			}
			if !slices.Equal(got, want) || cost != n || !slices.Equal(ptr, p0) || !slices.Equal(ids, i0) {
				t.Fatal("width, tie or input mutation", width, bit, got, n)
			}
		}
	}
	// A class emptied by earlier rows in this column provides a slot
	// for a new class. The fourth row joins the first nonempty support
	// of its own after the original three have moved.
	w := cutWindow{owner: make([]int, 4), nodes: make([]cutClass, 5)}
	w.extend([]int{0, 1, 2}, 1)
	w.extend([]int{2, 1, 0, 3}, 2)
	if w.used != 2 || w.free != 0 || w.cost != 17 {
		t.Fatal("reuse", w)
	}
}

func TestCutSearchSpace(t *testing.T) {
	ptr := make([]int, 4097)
	ids := make([]int, len(ptr)-1)
	for j := range ids {
		ids[j] = (j * 193) % 8192
		ptr[j+1] = j + 1
	}
	if n := testing.AllocsPerRun(3, func() { cutSearch(ptr, ids, 8192, 64) }); n > 4 {
		t.Fatal("allocations", n)
	}
}

func TestCutSearchFullWidth(t *testing.T) {
	// A single occupied position makes every placement equally costly.
	// Route the full uint16 coordinate range through the rolling table.
	ptr := make([]int, 65537)
	ptr[65536] = 1
	ends, n := cutSearch(ptr, []int{0}, 1, 256)
	if n != 7 || len(ends) != 256 {
		t.Fatal(n, ends)
	}
	for i, end := range ends {
		if end != 256*(i+1) {
			t.Fatal(i, end)
		}
	}
}
