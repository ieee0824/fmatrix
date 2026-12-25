//go:build chainbench

package blockdot

import (
	"fmt"
	"reflect"
	"testing"
)

func offerRecord(t *testing.T, p *Share4, a []int8) {
	t.Helper()
	if p == nil {
		t.Fatal("unrepresentable")
	}
	checkShareTerms(t, p, a, func(f, n int) bool { return f >= 2 && n >= 2 })
	fmt.Printf(",%d,%d,%d,%d,%d", len(p.table.size), len(p.table.positions), len(p.table.refs), len(p.direct), p.StepsA32())
}

// Reuse the reverse-mask controls on the new cases as well. The trial
// names for mixed prices are resolved using the earlier receipts.
func TestOffersArchive(t *testing.T) {
	visitSupportInputs(t, "FMATRIX_OFFER_MANIFEST", 41, func(name string, a []int8, m, k int, buf []byte) {
		priceArchiveRow(t, name, a, m, k, regularArchive)
		testRowInputs(t, name, a, m, k, buf)
		ptr, ids, headers := cutColumns(a, m, k)
		path := newBudgetPath(ptr, ids, len(headers))
		const cells = 196608
		extra := max(0, min(path.maxExtra-1, cells/(k+2)-1))
		fmt.Printf("offers,%s,%d,%d", name, path.maxExtra, extra)
		for _, near := range []bool{false, true} {
			q := TryTradeShare4(a, m, k, cells, near)
			cap := 4*len(q.table.headers) + 2*path.cap[k]
			if near {
				cap += 2 * extra
			}
			if !reflect.DeepEqual(q, TryBudgetShare4(a, m, k, cap, cells*8)) {
				t.Fatal(name, "different hard limit plan")
			}
			offerRecord(t, q, a)
		}
		old, _ := PickPrunedShare4(a, m, k)
		offerRecord(t, old, a)
		offerRecord(t, PickRowShare4(a, m, k), a)
		fmt.Println()
	})
}
