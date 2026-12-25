//go:build chainbench

package blockdot

import (
	"math"
	"math/bits"
	"slices"
	"testing"
)

// Expand every partition and every all-or-none choice, including ties.
// Compare all five prices, not just their best output.
func rowTrial(t *testing.T, rows [4]uint8, c, width int) (int, [5]int, [5]int) {
	t.Helper()
	a, plans, sizes, legal, opt, _ := smallSchedules(rows, c, width)
	s := newPricedColumns(a, 4*c, width)
	reach := shareDisjoint(s.ptr, s.ids, len(s.hdr))
	base := CertifyShare4(a, 4*c, width)
	var terms, lo [5]int
	for i, n := range sizes {
		covered := 0
		for _, p := range plans {
			covered = max(covered, n-p.direct[i])
		}
		if reach[i*c].best != covered || s.sizes[i*c].covered != bits.OnesCount8(legal[i]) {
			t.Fatal("coverage", rows, c, width, i, covered)
		}
	}
	for rule := RowDuplicate; rule <= RowDisjoint; rule++ {
		prices, _ := s.rowPrices(rule)
		score, partitions, cuts, answer := math.MaxInt, math.MaxInt, math.MaxInt, 0
		for _, p := range plans {
			cost := p.base
			for i, u := range p.direct {
				cost += c * u * (int(prices[i*c]) - 73)
			}
			count := bits.OnesCount(uint(p.cuts))
			if cost < score || cost == score && (count < partitions || count == partitions && p.cuts < cuts) {
				score, partitions, cuts, answer = cost, count, p.cuts, p.steps
			}
		}
		r := s.rowQuote(rule)
		if int(r.Score) != score || int(r.Steps) != answer || int(r.Lower) > opt || answer < opt {
			t.Fatal("row price", rows, c, width, rule, r, score, answer, opt)
		}
		terms[rule], lo[rule] = answer, int(r.Lower)
	}
	old := int(base.Steps)
	ab := min(old, terms[RowDuplicate], terms[RowCovered])
	pair := min(old, terms[RowDuplicate], terms[RowPair])
	chord, disjoint := min(pair, terms[RowChord]), min(pair, terms[RowDisjoint])
	baseline := int(base.Lower)
	both := max(baseline, lo[RowDuplicate], lo[RowPair])
	lower := [5]int{baseline, max(baseline, lo[RowDuplicate], lo[RowCovered]), both, max(both, lo[RowChord]), max(both, lo[RowDisjoint])}
	upper := [5]int{old, ab, pair, chord, disjoint}
	var loss, gap [5]int
	for i, v := range upper {
		loss[i], gap[i] = v-opt, v-lower[i]
	}
	return len(plans), loss, gap
}

func TestRowPricesSmall(t *testing.T) {
	for _, width := range []int{4, 5} {
		var rows [4]uint8
		count, plans := 0, 0
		var loss, miss, cert [5]int
		var rec func(int, uint8)
		rec = func(i int, start uint8) {
			if i < 4 {
				for v := start; v < 1<<width; v++ {
					rows[i] = v
					rec(i+1, v)
				}
				return
			}
			for _, c := range []int{1, 3, 10} {
				if width == 5 && c > 1 {
					continue
				}
				n, l, g := rowTrial(t, rows, c, width)
				count++
				plans += n
				for j := range loss {
					loss[j] += l[j]
					if l[j] != 0 {
						miss[j]++
					}
					if g[j] == 0 {
						cert[j]++
					}
				}
			}
		}
		rec(0, 1)
		t.Log("columns", width, "matrices", count, "plans", plans, "loss", loss, "miss", miss, "cert", cert)
		if width == 4 && (count != 9180 || plans != 171274 || loss != [5]int{3994, 0, 0, 0, 0} || cert[4] != 8862) {
			t.Fatal("4 columns")
		}
		if width == 5 && (count != 46376 || plans != 1054812 || loss != [5]int{17872, 68, 64, 0, 0} ||
			miss != [5]int{2446, 18, 16, 0, 0} || cert != [5]int{24627, 24770, 33807, 39635, 41534}) {
			t.Fatal("5 columns")
		}
	}
	_, loss, _ := rowTrial(t, [4]uint8{1, 15, 31, 63}, 1, 6)
	if loss[4] != 3 {
		t.Fatal("six-column counterexample", loss)
	}
}

func TestRowPricesShape(t *testing.T) {
	if TryRowShare4(nil, 1, 1, RowPair) != nil || TryRowShare4([]int8{1}, 1, 1, RowDisjoint+1) != nil {
		t.Fatal("input")
	}
	for _, k := range []int{256, 257, 65535, 65536} {
		a := make([]int8, 3*k)
		for i := range 3 {
			a[i*k], a[i*k+1], a[(i+1)*k-1] = 1, 1, 1
		}
		a[3*k-1] = 0
		s := newPricedColumns(a, 3, k)
		points, _ := s.rowPrices(RowDuplicate)
		if !slices.Equal(points, []uint16{368, 368, 0}) {
			t.Fatal("last column", k)
		}
		reach := shareDisjoint(s.ptr, s.ids, len(points))
		want := 2
		if k == 256 {
			want = 3
		}
		if reach[0].best != want || reach[1].best != want || reach[2].best != 2 {
			t.Fatal(k, reach)
		}
	}
	for n := 1; n <= 65536; n++ {
		for _, z := range []int{2, 3, 4, 5, 256, 4094, n} {
			if z > n {
				continue
			}
			p := int(directChord(n, z))
			if z >= 2 {
				diff := 2 * (73*z + directRemainder(n) - 64 - directRemainder(n-z) - p*z)
				if diff < -z || diff >= z {
					t.Fatal("round", n, z, p)
				}
			}
		}
	}
}

func TestRowPricesProducts(t *testing.T) {
	shareCases(func(a, b []int8, m, k int, _ []ShareRule) {
		if k > 517 {
			return
		}
		wanted := jointReference(a, b, m, k)
		best, _ := PickShare4(a, m, k)
		for r := RowDuplicate; r <= RowDisjoint; r++ {
			trial := TryRowShare4(a, m, k, r)
			if trial == nil || trial.Lower > best.StepsA32() {
				t.Fatal(k, r)
			}
			p := trial.Plan
			checkShareTerms(t, p, a, func(f, n int) bool { return f >= 2 && n >= 2 })
			y := make([]int32, 4*m)
			if p.MulGo4(y, b, make([]uint32, p.WorkLen4())) != nil || !slices.Equal(y, wanted) {
				t.Fatal("product")
			}
		}
	})
}
