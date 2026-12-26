//go:build !armprobe && !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

func TestRepairBoundary(t *testing.T) {
	cols := repairExample()
	for tail := range 9 {
		m := len(cols)/16 - tail
		for mode := range 3 {
			o := RepairOptions{Groups: 3, Windows: 1, RowsPerWindow: 17, MaxExceptions: 96, Compact: tail%2 == 1, Rewrite: mode == 1, Residual: mode == 2}
			p, ok := TryRepairProjection(cols[:16*m], m, 256, 16, o)
			if !ok {
				t.Fatal("plan")
			}
			b := bounded(t, make([]int8, 1024))
			for i := range b {
				b[i] = int8(7*i + i/4)
			}
			dst := bounded(t, make([]int32, 4*m))
			want := make([]int32, len(dst))
			w := bounded(t, make([]uint32, p.WorkLen4()))
			if p.Mul4(want, b, w) != nil {
				t.Fatal("reference")
			}
			if len(p.patch) > 0 {
				p.patch = bounded(t, p.patch)
			}
			if len(p.rows) > 0 {
				p.rows = bounded(t, p.rows)
				p.raw = bounded(t, p.raw)
			}
			if p.Accelerated().Mul4(dst, b, w) != nil || !slices.Equal(dst, want) {
				t.Fatal(mode, m)
			}
		}
	}
}
