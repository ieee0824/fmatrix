//go:build chainbench

package blockdot

import (
	"encoding/binary"
	"fmt"
	"testing"
)

// Decode the selected stream instead of reading the proxy from the DP.
// This also tests the row to header mapping across continuation slots.
func rowReceipt(t *testing.T, s *pricedColumns, q *RowQuote, rule RowRule) (int, int) {
	t.Helper()
	p := q.Plan
	rates, correction := s.rowPrices(rule)
	h, build, loops := 0, 0, 0
	for _, n := range p.table.size {
		build += shareTestBuild(int(n))
	}
	units := int64(16*build + 144*len(p.table.refs))
	for g, r := range s.sizes {
		for range max(1, (r.count+4093)/4094) {
			x := p.table.headers[h]
			h++
			raw, refs := int(x>>8&4095), int(x>>20&2047)
			units += int64(raw) * int64(rates[g])
			if refs > 0 {
				loops += 4 + 9*refs
			}
			if raw > 0 {
				loops++
			}
			for raw > 0 {
				n := min(256, raw)
				loops += 16 + 18*(n/4) + 6*(n%4)
				raw -= n
			}
		}
	}
	steps := 16*h + loops + build
	if len(p.table.size) > 0 {
		steps += 4
	}
	if h != len(p.table.headers) || units != q.Score || int64(steps) != q.Steps ||
		q.Lower != min(s.direct, int64(16*h)+((units+64+correction+15)>>4)) {
		t.Fatal("priced stream", rule, h, units, steps, q)
	}
	return build, loops
}

func TestRowQuoteArchive(t *testing.T) {
	visitPriceInputs(t, "FMATRIX_ROW_MANIFEST", func(name string, a []int8, m, k int, buf []byte) {
		testRowInputs(t, name, a, m, k, buf)
	})
}

func testRowInputs(t *testing.T, name string, a []int8, m, k int, buf []byte) {
	s := newPricedColumns(a, m, k)
	start := 64 + ((m*k + 31) &^ 31)
	answer := start + ((4*k + 31) &^ 31)
	b := make([]int8, 4*k)
	for i := range b {
		b[i] = int8(buf[start+i])
	}
	y := make([]int32, 4*m)
	match := shareDisjoint(s.ptr, s.ids, len(s.hdr))
	dup, _ := s.rowPrices(RowDuplicate)
	var whole, covered, disjoint, items int
	for g, r := range s.sizes {
		if dup[g] != 0 {
			whole++
		}
		if r.count > 0 && r.covered == r.count {
			covered++
		}
		if r.count > 0 && match[g].best == r.count {
			disjoint++
		}
		items += match[g].best
	}
	fmt.Printf("group,%s,%d,%d,%d,%d", name, whole, covered, disjoint, items)
	for r := RowDuplicate; r <= RowDisjoint; r++ {
		q := s.rowQuote(r)
		if q == nil {
			t.Fatal(name, r, "unrepresentable")
		}
		p := q.Plan
		build, loops := rowReceipt(t, s, q, r)
		checkShareTerms(t, p, a, func(f, n int) bool { return f >= 2 && n >= 2 })
		if err := p.MulGo4(y, b, make([]uint32, p.WorkLen4())); err != nil {
			t.Fatal(err)
		}
		for i, x := range y {
			if x != int32(binary.LittleEndian.Uint32(buf[answer+4*i:])) {
				t.Fatal(name, r, i)
			}
		}
		fmt.Printf(",%d,%d,%d,%d,%d,%d,%d,%d,%d", len(p.table.size), len(p.table.positions), len(p.table.refs), len(p.direct),
			build, loops, q.Score, q.Lower, q.Steps)
	}
	fmt.Println()
}
