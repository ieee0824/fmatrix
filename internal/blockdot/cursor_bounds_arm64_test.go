//go:build chainbench && !purego && (darwin || linux)

package blockdot

import (
	"fmt"
	"slices"
	"testing"
)

func TestCursorBounds(t *testing.T) {
	shareCases(func(a, b []int8, m, k int, rules []ShareRule) {
		t.Run(fmt.Sprintf("%d-%d", m, k), func(t *testing.T) {
			b = zipBounded(t, b)
			want := jointReference(a, b, m, k)
			for _, rule := range rules {
				p := NewCursor4(TryShare4(a, m, k, rule))
				q := &p.table
				q.headers = zipBounded(t, q.headers)
				q.positions = zipBounded(t, q.positions)
				q.size = zipBounded(t, q.size)
				q.refs = zipBounded(t, q.refs)
				w := zipBounded(t, make([]uint32, p.WorkLen4()))
				y := zipBounded(t, make([]int32, len(want)))
				for i := range w {
					w[i] = 0x86753421
				}
				for i := range y {
					y[i] = ^want[i]
				}
				if p.Mul4(y, b, w) != nil || !slices.Equal(y, want) {
					t.Fatal("wrong product", rule, y, want)
				}
				if p.Mul4(y[:1], b, w) != ErrShape || p.Mul4(y, b[1:], w) != ErrShape ||
					(len(w) > 0 && p.Mul4(y, b, w[:len(w)-1]) != ErrShape) {
					t.Fatal("shape")
				}
				if testing.AllocsPerRun(3, func() {
					if p.Mul4(y, b, w) != nil {
						panic("mul")
					}
				}) != 0 {
					t.Fatal("allocation")
				}
			}
		})
	})
}

func TestCursorExtremaBounds(t *testing.T) {
	p := cursorExtrema()
	q := &p.table
	q.headers = zipBounded(t, q.headers)
	q.positions = zipBounded(t, q.positions)
	q.size = zipBounded(t, q.size)
	q.refs = zipBounded(t, q.refs)
	b := zipBounded(t, make([]int8, 4*q.k))
	for i := range b {
		b[i] = -128
	}
	y := zipBounded(t, make([]int32, 4))
	w := zipBounded(t, make([]uint32, p.WorkLen4()))
	if p.Mul4(y, b, w) != nil || !slices.Equal(y, []int32{81920, 81920, 81920, 81920}) {
		t.Fatal("unsigned index", y)
	}
}
