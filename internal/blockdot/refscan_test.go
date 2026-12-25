//go:build armprobe || chainbench

package blockdot

import (
	"math"
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

// Enumerate every set of cuts. Candidate roots range from just the
// leftmost to either endpoint to all rows. No prefix recurrence.
func scanOracle(masks []uint16, roots int, packed bool) scanCost {
	m := len(masks)
	best := scanCost{words: math.MaxInt64}
	for cuts := 0; cuts < 1<<(m-1); cuts++ {
		var start int
		var c scanCost
		for i, mask := range masks {
			if i > start {
				c.reads += int64(bits.OnesCount16(mask ^ masks[i-1]))
			}
			if i != m-1 && cuts&(1<<i) == 0 {
				continue
			}
			d := bits.OnesCount16(masks[start])
			if roots == 1 {
				d = min(d, bits.OnesCount16(mask))
			}
			if roots == 2 {
				for _, x := range masks[start : i+1] {
					d = min(d, bits.OnesCount16(x))
				}
			}
			c.reads += int64(d)
			c.spans++
			start = i + 1
		}
		c.words = c.reads
		if packed {
			c.words += 2 * c.spans
		}
		if c.less(best) {
			best = c
		}
	}
	return best
}

func scanTerms(rows [][]uint16, classes int) ([]int32, []int32) {
	z := make([]int32, 4*classes)
	for j := range z {
		z[j] = int32((j*2077+191)%419 - 209)
	}
	want := make([]int32, 4*len(rows))
	for i, row := range rows {
		for _, x := range row {
			for d := range 4 {
				want[4*i+d] += z[4*int(x)+d]
			}
		}
	}
	return z, want
}

func testScan(t *testing.T, rows [][]uint16, classes int, both bool) *ScanRefs4 {
	t.Helper()
	p, err := refExample(rows, classes).ScanReferences(both)
	if err != nil {
		t.Fatal(err)
	}
	z, want := scanTerms(rows, classes)
	dst := slices.Clone(want)
	for i := range dst {
		dst[i] = ^dst[i]
	}
	p.restore(dst, z)
	if !slices.Equal(dst, want) {
		t.Fatal("wrong signed scan", len(rows))
	}
	if p.left.ids != nil || p.left.ends != nil || len(p.code) < len(rows) || p.Reads()+len(rows) > len(p.code) {
		t.Fatal("old index retained or bad count")
	}
	return p
}

func TestScanPartition(t *testing.T) {
	// 32768 sequences of five arbitrary subsets of three terms.
	var tight, backward int
	for code := range 1 << 15 {
		var sets [5]uint16
		var rows [5][]uint16
		for i := range sets {
			sets[i] = uint16(code>>(3*i)) & 7
			for b := range 3 {
				if sets[i]&(1<<b) != 0 {
					rows[i] = append(rows[i], uint16(b))
				}
			}
		}
		q := refExample(rows[:], 3)
		for _, packed := range []bool{false, true} {
			free := scanOracle(sets[:], 2, packed)
			for roots := 0; roots < 2; roots++ {
				var choice [5]uint32
				got := scanPlan(q, roots == 1, packed, choice[:])
				if want := scanOracle(sets[:], roots, packed); got != want {
					t.Fatal("partition", sets, roots, packed, got, want)
				}
				if roots == 1 {
					if 3*got.words > 4*free.words {
						t.Fatal("4/3 bound", sets)
					}
					if !packed && free.words > 0 && 3*got.words == 4*free.words {
						tight++
					}
				}
			}
		}
		plan := testScan(t, rows[:], 3, true)
		if plan.Reversed() > 0 {
			backward++
		}
		if int64(plan.ReferenceBytes()) != 2*(5+scanOracle(sets[:], 1, true).words) {
			t.Fatal("bytes", sets)
		}
	}
	if tight == 0 || backward == 0 {
		t.Fatal("missing sharp or reverse example")
	}
	t.Log("tight read bound", tight, "reverse interval", backward)
}

func scanRange(start, n int) []uint16 {
	out := make([]uint16, n)
	for j := range n {
		out[j] = uint16(j + start)
	}
	return out
}

func scanExtendedRows(minus, plus int) [][]uint16 {
	rows := [][]uint16{scanRange(0, 900+minus), scanRange(minus, 900+plus)}
	return rows
}

func TestScanWide(t *testing.T) {
	for _, size := range [][2]int{{254, 255}, {255, 254}, {255, 255}, {0, 256}, {256, 0}, {512, 527}} {
		a, b := size[0], size[1]
		rows := scanExtendedRows(a, b)
		p := testScan(t, rows, 2200, false)
		n := 2 + 900 + 2*a + b
		if a > 255 || b > 255 || a == 255 && b == 255 {
			n += 2
		}
		if p.Spans() != 1 || len(p.code) != n {
			t.Fatal("extended count", a, b, len(p.code), n)
		}
		testScan(t, rows, 2200, true)
	}
	rows := make([][]uint16, 1<<16)
	for i := range rows {
		rows[i] = []uint16{1, 65535}
	}
	rows[len(rows)-1] = []uint16{65535}
	p := testScan(t, rows, 1<<16, true)
	if p.Spans() != 1 || p.Reversed() != 1 || p.spans[0] != 65535 {
		t.Fatal("maximum row ID", p.spans)
	}
	testScan(t, [][]uint16{scanRange(0, 65534)}, 65536, true)
	if p, err := (*Factors4)(nil).ScanReferences(true); p != nil || err == nil {
		t.Fatal("nil")
	}
}

func TestScanRandomLists(t *testing.T) {
	rng := rand.New(rand.NewPCG(3880, 72))
	for test := range 512 {
		size := rng.IntN(94) + 1
		rows := make([][]uint16, rng.IntN(49)+1)
		for i := range rows {
			for x := range size {
				if rng.IntN(6) < (i+test)%7 {
					rows[i] = append(rows[i], uint16(x))
				}
			}
		}
		a := testScan(t, rows, size, false)
		b := testScan(t, rows, size, true)
		if a.ReferenceBytes() < b.ReferenceBytes() {
			t.Fatal("disabled direction improved result")
		}
	}
}
