package main

import (
	"bytes"
	"encoding/csv"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
)

type oracle struct {
	best, byCount, copies int64
	misses, bestMisses    int
	fixed                 int
}

// Enumerate all subsets of gaps. "fixed" forbids a delayed spill.
// "copies" grants free retention of slow copies across protected gaps,
// even without a bound on the number of slow locations.
func exhaustive(tr *trace, fast int, p prices) oracle {
	const inf = int64(1 << 60)
	n := len(tr.events)
	o := oracle{inf, inf, inf, n, n, n}
	chosen := make([]bool, n)
	seen := make([]int, n)
	for mask := range 1 << (n - tr.values) {
		active, other, maxOther := 0, 0, 0
		misses, runs, distinct := 0, 0, 0
		left, valid := mask, true
		for i, x := range tr.owner {
			prev := tr.prev[i]
			if prev >= 0 {
				if chosen[prev] {
					active--
				} else {
					other--
				}
			}
			if tr.next[i] < 0 {
				continue
			}
			chosen[i] = left&1 != 0
			left >>= 1
			if chosen[i] {
				active++
				if active > fast {
					valid = false
					break
				}
			} else {
				other++
				maxOther = max(maxOther, other)
				misses++
				if prev < 0 || chosen[prev] {
					runs++
				}
				if seen[x] != mask+1 {
					distinct++
					seen[x] = mask + 1
				}
			}
		}
		if !valid {
			continue
		}
		score := p.charge(misses, runs)
		if score < o.best || score == o.best && misses < o.bestMisses {
			o.best, o.bestMisses = score, misses
		}
		if misses < o.misses || misses == o.misses && score < o.byCount {
			o.misses, o.byCount = misses, score
		}
		o.copies = min(o.copies, p.charge(misses, distinct))
		if maxOther <= max(0, tr.peak-fast) {
			o.fixed = min(o.fixed, misses)
		}
	}
	return o
}

func check(t *testing.T, tr *trace, fast int, p prices) {
	t.Helper()
	want := exhaustive(tr, fast, p)
	for _, flow := range []bool{false, true} {
		var hot []bool
		if flow {
			hot = tr.optimal(fast, p)
		} else {
			hot = tr.greedy(fast)
		}
		img := tr.pack(hot, fast)
		got := tr.verify(hot, img)
		val := p.charge(got.misses, got.runs)
		if img.slowSlots != max(0, tr.peak-fast) ||
			flow && (val != want.best || got.misses != want.bestMisses) ||
			!flow && got.misses != want.misses ||
			p == (prices{1, 1}) && val*3 > 4*want.copies {
			t.Fatal(string(tr.events), fast, p, flow, got, val, want)
		}
	}
}

func TestTransferExhaustive(t *testing.T) {
	// Restricted growth strings: one representative per renaming,
	// omitting values that would be defined but never used.
	total := 0
	for n := 2; n <= 9; n++ {
		seq, count := make([]byte, n), make([]int, n)
		var visit func(int, int)
		visit = func(i, k int) {
			if i == n {
				if slices.Contains(count[:k], 1) {
					return
				}
				tr, err := parseTrace(string(seq))
				if err != nil {
					t.Fatal(err)
				}
				for fast := 0; fast <= k; fast++ {
					check(t, tr, fast, prices{1, 1})
					total++
				}
				return
			}
			for j := 0; j <= k; j++ {
				seq[i] = 'A' + byte(j)
				count[j]++
				visit(i+1, max(k, j+1))
				count[j]--
			}
		}
		visit(0, 0)
	}
	if total != 18330 {
		t.Fatal("cases", total)
	}
}

func TestTransferWeights(t *testing.T) {
	rng := rand.New(rand.NewPCG(27, 2027))
	for trial := range 120 {
		k := 2 + rng.IntN(5)
		seq := make([]rune, 2*k+rng.IntN(6))
		for i := range seq {
			seq[i] = '一' + rune(i%k)
		}
		rng.Shuffle(len(seq), func(i, j int) { seq[i], seq[j] = seq[j], seq[i] })
		tr, err := parseTrace(string(seq))
		if err != nil {
			t.Fatal(err)
		}
		p := []prices{{1, 0}, {0, 1}, {2, 17}, {9, 1}, {maxWeight, maxWeight - 1}}[trial%5]
		check(t, tr, rng.IntN(k+1), p)
	}
}

func TestDelayedSpill(t *testing.T) {
	tr, err := parseTrace("AXXYYBAUUVVB")
	if err != nil {
		t.Fatal(err)
	}
	p := prices{1, 1}
	want := exhaustive(tr, 1, p)
	if want.fixed != 3 || want.misses != 2 {
		t.Fatal(want)
	}
	for _, hot := range [][]bool{tr.greedy(1), tr.optimal(1, p)} {
		img := tr.pack(hot, 1)
		z := tr.verify(hot, img)
		if z.delayed != 1 || z.misses != 2 || z.runs != 2 || img.slow.n != 3 || img.bytes() != 6 {
			t.Fatal(z, img)
		}
		var forward, backward []record
		img.walk(false, func(_ int, r record) { forward = append(forward, r) })
		img.walk(true, func(_ int, r record) { backward = append(backward, r) })
		slices.Reverse(backward)
		if !slices.Equal(forward, backward) || forward[5].after != fastBank || !forward[6].move ||
			forward[6].before != slowBank || forward[6].after != none || forward[11].before != slowBank {
			t.Fatal(forward, backward)
		}
	}
}

// Event 3 consumes B in slow[0], spills A to that slot, and puts B in
// fast[0]. The transpose has to take B out before restoring A there.
func TestDelayedSwap(t *testing.T) {
	tr, err := parseTrace("ABABBA")
	if err != nil {
		t.Fatal(err)
	}
	hot := tr.greedy(1)
	img := tr.pack(hot, 1)
	z := tr.verify(hot, img)
	if z.delayed != 1 || z.misses != 2 || z.runs != 2 {
		t.Fatal(z)
	}
	var swap record
	img.walk(true, func(i int, r record) {
		if i == 3 {
			swap = r
		}
	})
	if !swap.move || swap.before != slowBank || swap.after != fastBank || swap.fast != 0 || swap.slow != 0 {
		t.Fatal(swap)
	}
}

func TestFlowTradeoff(t *testing.T) {
	p := prices{1, 1}
	for _, tc := range []struct {
		seq           string
		fast          int
		best, byCount int64
		copies        int64
	}{
		{"ABABBAABBA", 1, 13, 13, 13},
		{"ABBAACCAADDA", 1, 12, 12, 10},
		{"ACBDDDCACABCDBDBCCDBCAD", 2, 23, 24, 0},
	} {
		tr, err := parseTrace(tc.seq)
		if err != nil {
			t.Fatal(err)
		}
		o := exhaustive(tr, tc.fast, p)
		if o.best != tc.best || o.byCount != tc.byCount || tc.copies != 0 && o.copies != tc.copies {
			t.Fatal(tc.seq, o)
		}
		h := tr.optimal(tc.fast, p)
		z := tr.verify(h, tr.pack(h, tc.fast))
		if p.charge(z.misses, z.runs) != o.best || z.misses != o.bestMisses {
			t.Fatal(tc.seq, z, o)
		}
	}
}

func TestPackedFields(t *testing.T) {
	for width := 0; width <= 12; width++ {
		v := field{width: width}
		for i := range 201 {
			v.append((143*i + 219) & ((1 << width) - 1))
		}
		if len(v.data) != (201*width+7)/8 {
			t.Fatal("packing length", width)
		}
		for i := 200; i >= 0; i-- {
			if v.at(i) != (143*i+219)&((1<<width)-1) {
				t.Fatal("packing value", i, width)
			}
		}
	}
}

func TestTransferCSV(t *testing.T) {
	for _, detail := range []bool{false, true} {
		var b bytes.Buffer
		if err := compare(&b, examples, prices{1, 1}, detail); err != nil {
			t.Fatal(err)
		}
		rows, err := csv.NewReader(&b).ReadAll()
		if err != nil {
			t.Fatal(err)
		}
		want := 1 + 2*len(examples)
		if detail {
			want = 1
			for _, e := range examples {
				want += 2 * len([]rune(e.events))
			}
		}
		if len(rows) != want {
			t.Fatal(detail, len(rows), want)
		}
	}
	for _, s := range []string{"A", "AB", "AAB", "\xff\xff", strings.Repeat("A", maxEvents+1)} {
		if _, err := parseTrace(s); err == nil {
			t.Fatal("invalid trace accepted", s)
		}
	}
	for _, p := range []prices{{}, {-1, 1}, {1, -1}, {maxWeight + 1, 0}} {
		if p.validate() == nil {
			t.Fatal("invalid prices accepted", p)
		}
	}
}
