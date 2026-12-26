//go:build chainbench && !purego

package blockdot

import (
	"slices"
	"testing"

	"fmatrix/internal/roworder"
)

func TestMatchedSlot(t *testing.T) {
	rows := [][]uint16{{1, 2, 4}, {0, 3}, {1, 2, 3}, {0, 3}, {1, 2}}
	q := refExample(rows, 5)
	span, err := q.ScanReferences(true)
	if err != nil {
		t.Fatal(err)
	}
	var orders []*OrderedRefs4
	for _, perm := range [][]int{nil, {4, 0, 2, 3, 1}} {
		plan, err := q.OrderReferences(roworder.Fixed(rows, perm, false))
		if err != nil {
			t.Fatal(err)
		}
		orders = append(orders, plan)
	}
	slot := NewPlanSlot4(span, orders)
	z, want := scanTerms(rows, 5)
	got := make([]int32, len(want))
	for _, i := range []int{0, 1, 1, 0} {
		slot.LoadSpan(span)
		if slot.Span.Restore4(got, z) != nil || !slices.Equal(got, want) {
			t.Fatal("span")
		}
		clear(got)
		slot.LoadOrder(orders[i])
		if &slot.Span.spans[0] != &slot.Order.desc[0] || &slot.Span.code[0] != &slot.Order.data[0] ||
			&slot.Order.desc[0] == &orders[i].desc[0] || &slot.Order.data[0] == &orders[i].data[0] {
			t.Fatal("unexpected alias or address")
		}
		if slot.Order.Restore4(got, z) != nil || !slices.Equal(got, want) {
			t.Fatal("order")
		}
		clear(got)
	}
	if testing.AllocsPerRun(50, func() {
		slot.LoadOrder(orders[0])
		slot.LoadOrder(orders[1])
		slot.LoadSpan(span)
	}) != 0 {
		t.Fatal("allocating setup")
	}
}
