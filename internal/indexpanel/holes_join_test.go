//go:build !armprobe

package indexpanel

import (
	"fmt"
	"math/bits"
	"slices"
	"testing"
)

func TestJoinBookRanks(t *testing.T) {
	var q JoinBook
	q.offsets()
	if q.Bytes() != 310740 {
		t.Fatal(q.Bytes())
	}
	seen := make([]bool, len(q.word))
	for mask := range uint32(1 << 22) {
		if bits.OnesCount32(mask) != 6 {
			continue
		}
		idx := q.index(mask)
		if seen[idx] {
			t.Fatal("duplicate", mask, idx)
		}
		seen[idx] = true
	}
	if slices.Contains(seen, false) {
		t.Fatal("missing rank")
	}
}

func TestJoinedHolesAll(t *testing.T) {
	cols := allHoleSupports(22)
	m := len(cols) / 16
	for _, test := range []struct {
		layout            JoinLayout
		slots, width, aux int
	}{
		{Join8, 2560, 17, 0}, {Join16, 3072, 17, 0}, {JoinCompact, 836, 17, 1005},
		{Join18, 826, 18, 0}, {JoinExpanded, 8338, 17, 0}, {JoinShared, 2048, 17, 0},
	} {
		t.Run(fmt.Sprint(test.layout), func(t *testing.T) {
			raw := slices.Clone(cols)
			p, err := PackJoinedHoles(raw, m, 256, test.layout)
			if err != nil {
				t.Fatal(err)
			}
			clear(raw)
			if test.slots != len(p.h.recipes) {
				t.Fatal("capacity", len(p.h.recipes))
			}
			verifySmallWidth(t, "join", p, &p.h, cols, test.width, test.aux, 8*test.slots)
			if test.layout == JoinExpanded {
				q, err := PackLookupHoles(cols, m, 256)
				if err != nil || !slices.Equal(q.h.data, p.h.data) {
					t.Fatal("changed lookup words", err)
				}
				for i := range m {
					a, b := p.row(i)
					x, y := q.row(i)
					if a != x || p.h.recipes[a] != q.h.recipes[x] || p.h.recipes[b] != q.h.recipes[y] {
						t.Fatal("changed split", i)
					}
				}
			}
		})
	}
}

func TestJoinBookReuse(t *testing.T) {
	q, err := NewJoinBook(Join8)
	if err != nil {
		t.Fatal(err)
	}
	for _, base := range []byte{0, 128, 234} {
		var cols []byte
		for i := range 22 {
			for j := range 22 {
				if (j+i)%22 >= 6 {
					cols = append(cols, base+byte(j))
				}
			}
		}
		p, err := q.Pack(cols, 22, 256)
		if err != nil {
			t.Fatal(err)
		}
		b := make([]int8, 1024)
		for i := range b {
			b[i] = int8(13*i + 7)
		}
		out := make([]int32, 88)
		if err := p.Mul4(out, b, make([]uint32, p.WorkLen4())); err != nil {
			t.Fatal(err)
		}
		for i, c := range cols {
			for j := range 4 {
				out[4*(i/16)+j] -= int32(b[4*int(c)+j])
			}
		}
		for _, x := range out {
			if x != 0 {
				t.Fatal(base, x)
			}
		}
	}
}

func TestJoinedHolesDecline(t *testing.T) {
	if (*JoinedHoles)(nil).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
	for _, q := range []*JoinBook{nil, {}} {
		if _, err := q.Pack(nil, 0, 0); err != ErrShape {
			t.Fatal("empty book")
		}
	}
	for _, l := range []JoinLayout{0, JoinExpanded, 255} {
		if _, err := NewJoinBook(l); err != ErrShape {
			t.Fatal("invalid book")
		}
	}
	cols := allHoleSupports(21)
	for _, l := range []JoinLayout{Join8, Join16, JoinCompact, Join18, JoinExpanded, JoinShared, 0, 255} {
		if _, err := PackJoinedHoles(cols, len(cols)/16, 256, l); err != ErrShape {
			t.Fatal("bad shape")
		}
	}
}
