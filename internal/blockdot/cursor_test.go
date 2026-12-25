//go:build armprobe || chainbench

package blockdot

import (
	"slices"
	"testing"
)

func TestCursorPacking(t *testing.T) {
	if NewCursor4(nil) != nil || (*Cursor4)(nil).MulGo4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	var mixed, long, refs, last bool
	shareCases(func(a, b []int8, m, k int, rules []ShareRule) {
		want := jointReference(a, b, m, k)
		for _, r := range rules {
			src := TryShare4(a, m, k, r)
			p := NewCursor4(src)
			if p.Bytes() != src.Bytes() || p.WorkLen4() != src.WorkLen4() || !slices.Equal(p.table.headers, src.table.headers) {
				t.Fatal("changed layout or counts")
			}
			// Reconstruct the two separate sequences across every header.
			var u, v []uint16
			pos := 0
			for _, h := range p.table.headers {
				n, f := int(h>>8&4095), int(h>>20&2047)
				mixed = mixed || n*f > 0
				long = long || n == 4094
				refs = refs || f == 2047
				v = append(v, p.table.refs[pos:pos+f]...)
				pos += f
				u = append(u, p.table.refs[pos:pos+n]...)
				pos += n
			}
			if pos != len(p.table.refs) || !slices.Equal(u, src.direct) || !slices.Equal(v, src.table.refs) {
				t.Fatal("different indices", m, k, r)
			}
			last = last || slices.Contains(u, 65535)
			w := make([]uint32, p.WorkLen4())
			y := make([]int32, len(want))
			if p.MulGo4(y, b, w) != nil || !slices.Equal(y, want) || p.MulGo4(y, b[1:], w) != ErrShape {
				t.Fatal("product", m, k, r)
			}
		}
	})
	if !mixed || !long || !refs || !last {
		t.Fatal("missing coverage", mixed, long, refs, last)
	}
}

// Charge actual loop groups. The common gathers, multiplies and tail
// body cancel, but the two tail tests still count for every chunk.
func cursorCounterCost(headers []uint32, packed bool) (steps, bytes int) {
	if !packed {
		steps++ // save end
		bytes += 4
	}
	for _, h := range headers {
		if !packed {
			steps++ // reload end
			bytes += 4
		}
		u := int(h >> 8 & 4095)
		if u == 0 {
			continue
		}
		if packed {
			steps += 2 // test the high nibble, branch
			if u < 256 {
				steps += 2 + 2 + 2 + 5 + 1 // clear, four test, tail test, scale, done
				continue
			}
			steps += 3 // save, extract, restore
			bytes += 8
		}
		for u > 0 {
			steps += 3 + 2 + 2 + 2 + 5 + 2 // limit, clear, four test, tail test, scale, repeat
			u -= min(u, 256)
		}
	}
	return steps, bytes
}

func TestCursorCounter(t *testing.T) {
	check := func(h []uint32) {
		a, x := cursorCounterCost(h, false)
		b, y := cursorCounterCost(h, true)
		p := Cursor4{Cut4{headers: h}}
		if p.PreferRegisterA32() != (b <= a) || b <= a && y >= x {
			t.Fatal("counter choice", h, a, b, x, y)
		}
	}
	for u := range 4095 {
		check([]uint32{cutLast | 2047<<20 | uint32(u)<<8 | 128})
	}
	for short := range 33 {
		for long := range 33 {
			for empty := range 17 {
				h := make([]uint32, empty+short+long)
				for i := range short {
					h[i] = 255 << 8
				}
				for i := range long {
					h[short+i] = 256 << 8
				}
				if len(h) > 0 {
					check(h)
				}
			}
		}
	}
}

// One header can consume IDs and direct positions at both extrema.
// A synthetic table avoids allocating a multi-gigabyte dense matrix.
func cursorExtrema() *Cursor4 {
	const entries = 1 << 16
	q := Cut4{m: 1, k: entries, headers: []uint32{cutLast | 2<<20 | 1<<8 | 128},
		size: make([]uint16, entries), positions: make([]uint16, 2*entries), refs: []uint16{0, 65535, 65535}}
	for i := range q.size {
		q.size[i] = 2
		q.positions[2*i] = uint16(i % 65530)
		q.positions[2*i+1] = uint16(i%65530 + 1)
	}
	return &Cursor4{q}
}

func TestCursorExtrema(t *testing.T) {
	p := cursorExtrema()
	b := make([]int8, p.table.k*4)
	for i := range b {
		b[i] = -128
	}
	y := make([]int32, 4)
	if p.MulGo4(y, b, make([]uint32, p.WorkLen4())) != nil || !slices.Equal(y, []int32{81920, 81920, 81920, 81920}) {
		t.Fatal("unsigned index", y)
	}
}
