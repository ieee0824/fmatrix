package main

import (
	"bytes"
	"encoding/csv"
	"slices"
	"testing"

	"fmatrix/factorgrid"
)

func checked(t *testing.T, c example, fee uint32) report {
	t.Helper()
	got, err := audit(c, fee)
	if err != nil {
		t.Fatal(c.name, err)
	}
	return got
}

func find(t *testing.T, b report, plan string) row {
	t.Helper()
	for _, r := range b.rows {
		if r.method == plan {
			return r
		}
	}
	t.Fatalf("missing plan %q", plan)
	return row{}
}

func TestSynthetic(t *testing.T) {
	cases, err := synthetic()
	if err != nil {
		t.Fatal(err)
	}
	if len(cases) != 24 {
		t.Fatalf("expected 24 cases, got %d", len(cases))
	}
	var buf bytes.Buffer
	if err := writeCSV(&buf, cases, "", 0); err != nil {
		t.Fatal(err)
	}
	data, err := csv.NewReader(&buf).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(data[0], columns) || len(data) != 1+len(cases)*(3+len(trials)) {
		t.Fatal("wrong CSV shape")
	}
	for j, c := range cases {
		if slices.Equal(c.train, c.future) {
			t.Fatalf("duplicate batches in %q", c.name)
		}
		if data[1+j*(3+len(trials))][0] != c.name {
			t.Fatal("case order")
		}
	}
}

func TestCasesAndBudgets(t *testing.T) {
	for _, k := range []int{8, 32} {
		b := checked(t, sharp(k), 0)
		m := k * (k + 1)
		if b.opt != uint64(5*m+22*k+13) {
			t.Fatal("five-column optimum", k, b.opt)
		}
		for _, name := range []string{"upper", "linear"} {
			r := find(t, b, name)
			if r.train != uint64(6*m+22*k+6) {
				t.Fatal(name, k, r.train)
			}
		}
	}
	for _, k := range []int{4, 8, 16} {
		b := checked(t, shift(k), 0)
		if b.opt != uint64(k) || b.newOpt != uint64(5*k-3) {
			t.Fatal(k, b.opt, b.newOpt)
		}
		for _, name := range []string{"exact", "bits", "auto"} {
			r := find(t, b, name)
			if r.future < uint64(k*k+5*k-3) {
				t.Fatal("missed support shift", k, name, r.future)
			}
		}
	}
	b := checked(t, stitch(), 0)
	if r := find(t, b, "upper1"); r.train != 49 || r.stats.BestSingle != 50 || r.stats.Lower != 47 {
		t.Fatal("recombination", r)
	}
	c := periodic()
	b = checked(t, c, 0)
	cap := find(t, b, "capped")
	if cap.chosen != "runs" || cap.stats.Checks >= find(t, b, "exact").stats.Checks {
		t.Fatal("missing fallback", cap)
	}
	for _, o := range []factorgrid.MergeTrainOptions{
		{Checks: cap.stats.Checks - 1},
		{Mode: factorgrid.TrainExact, Checks: cap.stats.Checks},
		{MaxPositions: c.d},
	} {
		if _, _, err := factorgrid.CompileMergeTrain(c.a, c.m, c.d, c.train, c.n, o); err != factorgrid.ErrMergeLimit {
			t.Fatal(o, err)
		}
	}
}

func TestSignsAndBitmaps(t *testing.T) {
	const x int64 = -1 << 63
	c := example{"wrap", 5, 6, 65,
		[]int64{x, 2, 0, 4, 0, 1, x, -2, 0, -4, 0, -1, 0, 0, 0, 0, 0, 0, 0, 0, 3, 0, 0, 0, x, x, 0, 0, 0, x},
		make([]int64, 6*65), make([]int64, 6*65)}
	for i := range c.train {
		c.train[i] = [...]int64{x, 1, -2, 0, 1 << 62, 3}[i%6]
		c.future[i] = int64(i - 33)
	}
	for _, fee := range []uint32{0, 3, 1<<32 - 1} {
		checked(t, c, fee)
	}
	clear(c.a)
	b := checked(t, c, 1)
	if b.opt != 0 || b.newOpt != 0 {
		t.Fatal("empty matrix")
	}
}

// Inspect the equal-value runs in a single dense prefix vector from
// scratch. The cover extends only across the gaps between older runs.
func covered(p [8]int, l, k, r int) bool {
	if p[k] == p[r] {
		return false
	}
	cut, other := r, p[r]
	for cut > 0 {
		v := p[cut-1]
		if v != p[r] {
			if other != p[r] && v != other {
				break
			}
			other = v
		}
		cut--
	}
	var starts, ends [8]int
	n := 0
	for j := 0; j < min(cut, k); j++ {
		if p[j] != p[r] {
			continue
		}
		if j == 0 || p[j-1] != p[r] {
			starts[n] = j
			n++
		}
		ends[n-1] = j
	}
	return n >= 3 && starts[0] <= l && l <= ends[n-2]
}

func TestRunsMinimalColumns(t *testing.T) {
	// Standardize labels by first occurrence. All equality patterns
	// of up to eight prefixes occur as prefixes of these 4,140 words.
	var p [8]int
	var words int
	var disputed [8]int
	var grow func(int, int)
	grow = func(at, top int) {
		if at < 8 {
			for i := 0; i <= top+1; i++ {
				p[at] = i
				grow(at+1, max(i, top))
			}
			return
		}
		words++
		for r := 2; r <= 7; r++ {
			for k := 1; k < r; k++ {
				for l := 0; l < k; l++ {
					if p[l] == p[r] || !covered(p, l, k, r) {
						continue
					}
					if r != 7 || l != 1 || (k != 5 && k != 6) {
						t.Fatal("unexpected excess", l, k, r)
					}
					disputed[k]++
				}
			}
		}
	}
	grow(1, 0)
	if words != 4140 || disputed[5] != 10 || disputed[6] != 10 {
		t.Fatal("missing equality patterns")
	}
}

// Enumerate all ordered trees without the sweep. Directly reconstruct
// the covered set and its lower price on every physical split.
// Each recursive bill is the cost of one entire tree.
func TestStrictRunsLoss(t *testing.T) {
	c := tail()
	type bill struct{ trueCost, lower int }
	var all func(l, r int) []bill
	all = func(l, r int) []bill {
		if r-l == 1 {
			return []bill{{}}
		}
		var out []bill
		for k := l + 1; k < r; k++ {
			var price, a, b, z, known, unseen int
			for h := range c.n {
				var p [8]int
				for j := range c.d {
					p[j+1] = p[j] + int(c.train[j*c.n+h])
				}
				left, right := p[l] != p[k], p[k] != p[r]
				if left {
					price++
					a++
				}
				if right {
					price++
					b++
				}
				if left && right {
					price++
				}
				if p[l] != p[r] {
					z++
				}
				if covered(p, l, k, r) {
					unseen++
				} else if left && p[l] == p[r] {
					known++
				}
			}
			lower := 2*(a+b) - z - min(a, b, c.n-z, (a+b-z)/2, known+unseen)
			if l == 1 && k == 6 && r == 7 {
				if price != 12 || lower != 10 {
					t.Fatal("wrong disputed split")
				}
			} else if price != lower {
				t.Fatal("unexpected split loss", l, k, r)
			}
			left, right := all(l, k), all(k, r)
			for _, a := range left {
				for _, b := range right {
					out = append(out, bill{a.trueCost + b.trueCost + price, a.lower + b.lower + lower})
				}
			}
		}
		return out
	}
	list := all(0, c.d)
	var opt, winners, cheap, bad int
	for _, b := range list {
		if b.trueCost < 55 || b.lower < 54 {
			t.Fatal("cheaper witness", b)
		}
		if b.trueCost == 55 {
			opt++
		}
		if b.lower == 54 {
			winners++
			cheap = b.lower
			bad = b.trueCost
		}
	}
	if len(list) != 132 || opt != 5 || winners != 1 || bad != 56 || cheap != 54 {
		t.Fatal(len(list), opt, winners, cheap, bad)
	}
	b := checked(t, c, 0)
	r := find(t, b, "runs")
	if b.opt != 55 || r.train != 56 || r.stats.Lower != 54 || find(t, b, "runs1").train != 55 {
		t.Fatal("runs gap", b.opt, r)
	}
}

func TestDeterministicCSV(t *testing.T) {
	var a, b bytes.Buffer
	cases := []example{tail(), periodic()}
	for _, buf := range []*bytes.Buffer{&a, &b} {
		if err := writeCSV(buf, cases, "tail-7", 3); err != nil {
			t.Fatal(err)
		}
	}
	if !bytes.Equal(a.Bytes(), b.Bytes()) || bytes.Contains(a.Bytes(), []byte("period-3")) {
		t.Fatal("filter or nondeterminism")
	}
	if err := writeCSV(&b, cases, "missing", 0); err == nil {
		t.Fatal("empty selection")
	}
}
