//go:build !armprobe && !purego

package indexpanel

import "testing"

func TestScheduledHolesAll(t *testing.T) {
	cols := allHoleSupports(22)
	m := len(cols) / 16
	must := func(p Product, err error) Product {
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	fixed := must(PackTightHoles(cols, m, 256, 18))
	lookup := must(PackLookupHoles(cols, m, 256))
	small := must(PackJoinedHoles(cols, m, 256, Join18))
	shared := must(PackJoinedHoles(cols, m, 256, JoinShared))
	for _, tc := range []struct {
		label           string
		source          Product
		order           TripleOrder
		width, extra, n int
	}{
		{"fixed", fixed, TriplePairs, 18, 0, 848},
		{"lookup", lookup, TriplePairs, 17, 15652, 836},
		{"small", small, TriplePairs, 18, 0, 826},
		{"shared", shared, TriplePairs, 17, 0, 2048},
		{"chain", shared, TripleChain, 17, 0, 2048},
		{"star", shared, TripleStar, 17, 0, 2048},
	} {
		t.Run(tc.label, func(t *testing.T) {
			p, err := ScheduleHoles(tc.source, tc.order)
			if err != nil {
				t.Fatal(err)
			}
			verifySmallWidth(t, tc.label, p, p.h, cols, tc.width, tc.extra, 8*tc.n)
			// Sentinels are never read. Fill them with garbage and
			// re-use the table for unrelated, one-hot right sides.
			w := make([]uint32, p.WorkLen4()+2)
			b := make([]int8, 1024)
			for i := range w {
				w[i] = 0xd0c0ffee
			}
			ref := make([]uint32, p.WorkLen4())
			for i, x := range p.h.active {
				clear(b)
				b[4*int(x)+i%4] = int8(127 - 12*i)
				p.h.laneTable(b, ref)
				p.emit(&w[1], &b[0], &p.h.active[0])
				for j, recipe := range p.h.recipes {
					if recipe != 32767 && roundEntry(w[1:], j) != roundEntry(ref, j) {
						t.Fatalf("basis %d, slot %d", i, j)
					}
				}
				if w[0] != 0xd0c0ffee || w[len(w)-1] != 0xd0c0ffee {
					t.Fatal("overwrite")
				}
			}
		})
	}
	for _, q := range []Product{nil, (*JoinedHoles)(nil), fixed, lookup, small, fixed.(*TightHoles).Digits(), lookup.(*LookupHoles).Digits()} {
		if _, err := ScheduleHoles(q, TripleStar); err == nil {
			t.Fatal("accepted unsupported plan")
		}
	}
	if _, err := ScheduleHoles(shared, 0); err == nil {
		t.Fatal("invalid order")
	}
	if _, err := ScheduleHoles(fixed.(*TightHoles).Digits(), TriplePairs); err == nil {
		t.Fatal("six-byte")
	}
}
