//go:build !purego && !armprobe && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
)

func TestMirrorEndOfPage(t *testing.T) {
	for _, s := range [][2]int{{6, 3}, {9, 3}, {10, 4}, {16, 8}, {22, 3}, {22, 11}} {
		n, a := s[0], s[1]
		b := bounded(t, make([]int8, 4*n))
		for j := range b {
			b[j] = int8(131*j + 127)
		}
		ref, _ := colexReference(n, a, b)
		out := bounded(t, make([]int32, len(ref)))
		for mode := MirrorPath; mode <= MirrorLevel3; mode++ {
			p, e := NewMirror(n, a, mode)
			if e != nil {
				t.Fatal(s, mode, e)
			}
			if p.level != nil {
				p.level.diffs = bounded(t, p.level.diffs)
				p.level.ops = bounded(t, p.level.ops)
			} else {
				p.tape = bounded(t, p.tape)
			}
			var w []uint32
			if p.work != 0 {
				w = bounded(t, make([]uint32, p.work))
			}
			for j, v := range ref {
				out[j] = ^v
			}
			if p.Mul4(out, b, w) != nil || !slices.Equal(out, ref) {
				t.Fatal(s, mode)
			}
		}
	}
}
