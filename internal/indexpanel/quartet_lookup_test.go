//go:build !armprobe

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestQuartetLookup(t *testing.T) {
	q := NewQuartetLookup()
	if q.Bytes() != 43808 {
		t.Fatal(q.Bytes())
	}
	for _, cols := range [][]byte{quotaColumns(1), quotaColumns(3), circleBoundary(), quotaColumns(65536)} {
		m := len(cols) / 16
		reference, err := PackCircleFour(cols, m, 128, 16, true, true)
		if err != nil {
			t.Fatal(err)
		}
		for _, vec := range []bool{false, true} {
			got, err := q.Pack(cols, m, 128, 16, vec)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got.wide, reference.wide) || got.Bytes() != reference.Bytes() {
				t.Fatal("wrong table")
			}
			for i := range m {
				if got.tag[i] != reference.tag[i] || got.low[i] != reference.low[i] {
					t.Fatal("different stream", i, vec, cols[i*16:i*16+16], got.tag[i], reference.tag[i], got.low[i], reference.low[i])
				}
			}
			if m <= 8192 {
				checkNarrowProduct(t, m, cols, got)
			}
		}
	}
}

func TestQuartetLookupBadRows(t *testing.T) {
	q := NewQuartetLookup()
	r := rand.New(rand.NewPCG(429, 712))
	var low [3]uint64
	var tags [3]uint16
	const sentinel = 0x1375
	low[2], tags[2] = sentinel, sentinel
	p := &CircleFour{low: low[:2:2], tag: tags[:2:2]}
	x := quotaColumns(2)
	if _, err := new(QuartetLookup).Pack(x, 2, 128, 16, true); err != ErrShape {
		t.Fatal("uninitialized lookup")
	}
	for i := range x {
		old := x[i]
		for j := range 256 {
			x[i] = byte(j)
			if q.vector(p, x) != validColumns(x, 2, 128, 16) {
				t.Fatal(i, j, x)
			}
		}
		x[i] = old
	}
	for i := range 10000 {
		for j := range x {
			x[j] = byte(r.Uint32())
		}
		if q.vector(p, x) != validColumns(x, 2, 128, 16) {
			t.Fatal(i, x)
		}
	}
	if low[2] != sentinel || tags[2] != sentinel {
		t.Fatal("destination overrun")
	}
}
