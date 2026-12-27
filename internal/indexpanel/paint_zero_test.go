//go:build !armprobe

package indexpanel

import (
	"slices"
	"testing"
	"unsafe"
)

func checkPaintZero(t *testing.T, a []int8, k, left, right int, compact bool) {
	t.Helper()
	m := len(a) / k
	p, err := PackPaint(a, m, k, left, right, compact)
	if err != nil {
		t.Fatal(m, k, compact, err)
	}
	codes, tree, lookup := slices.Clone(p.rows), slices.Clone(p.tree), slices.Clone(p.lookup)
	work := make([]uint32, p.WorkLen4()+3)
	output := make([]int32, 4*m+2)
	dst := output[1 : len(output)-1 : len(output)-1]
	b := make([]int8, 4*k)
	ref, refTable := make([]int32, 4*m), make([]uint32, p.WorkLen4())
	want := make([]int32, 4*m)
	for trial := range 2 {
		for v := range k {
			b[4*v], b[4*v+1] = -128, 127
			b[4*v+2], b[4*v+3] = int8(31*v-48*trial), int8(v*63+trial)
			if trial == 1 && v&1 != 0 {
				b[4*v], b[4*v+1] = 127, -128
			}
		}
		input := slices.Clone(b)
		clear(want)
		for i, bit := range a {
			if bit != 0 {
				for j := range 4 {
					want[4*(i/k)+j] += int32(b[4*(i%k)+j])
				}
			}
		}
		if err := p.MulGo4(ref, b, refTable); err != nil || !slices.Equal(want, ref) {
			t.Fatal("reference", err)
		}
		// The same rows must work with both possible doubleword
		// alignments and without any preinitialized table entries.
		for _, off := range []int{1, 2} {
			end := off + p.WorkLen4()
			w := work[off:end:end]
			for j := range work {
				work[j] = 0x9f78abcd
			}
			for j := range output {
				output[j] = -555555
			}
			if err := p.MulZero4(dst, b, w); err != nil {
				t.Fatal(m, k, compact, off, err)
			}
			if !slices.Equal(dst, want) || !slices.Equal(w, refTable) {
				t.Fatalf("product or table: m=%d k=%d compact=%v trial=%d off=%d", m, k, compact, trial, off)
			}
			if work[off-1] != 0x9f78abcd || work[end] != 0x9f78abcd ||
				output[0] != -555555 || output[len(output)-1] != -555555 ||
				!slices.Equal(input, b) || !slices.Equal(codes, p.rows) ||
				!slices.Equal(tree, p.tree) || !slices.Equal(lookup, p.lookup) {
				t.Fatal("outside destination or plan modified", m, k, compact, trial, off)
			}
		}
	}
}

func TestPaintZeroProducts(t *testing.T) {
	example := makePaintExample()
	for _, compact := range []bool{false, true} {
		checkPaintZero(t, example, 128, 64, 56, compact)
		checkPaintZero(t, makePaintRows(128, []int{63, 127}), 128, 64, 64, compact)
		sample := [][]int{{3, 4, 8}, {1, 4}, {1, 4, 9}, {1, 7, 10}, {2, 6}, {2, 5, 9}}
		var rows [][]int
		for m := range 17 {
			rows = append(rows, sample[m%len(sample)])
			checkPaintZero(t, makePaintRows(11, rows...), 11, 4, 4, compact)
		}
		// A long path with alternating colors has large intermediate
		// corrections and small final sums. Both selectors reach 63.
		rows = nil
		for i := range 62 {
			rows = append(rows, []int{i, 64 + i, 126}, []int{i + 1, 64 + i, 127})
		}
		rows = append(rows, []int{63, 64, 126})
		checkPaintZero(t, makePaintRows(128, rows...), 128, 64, 62, compact)
	}
	// Full rows can address slot 252.
	var rows [][]int
	for i := range 126 {
		rows = append(rows, []int{0, 1 + i, 127})
	}
	checkPaintZero(t, makePaintRows(128, rows...), 128, 1, 126, false)
}

func TestPaintZeroShape(t *testing.T) {
	for _, p := range []*PaintPlan{nil, {}} {
		if p.MulZero4(nil, nil, nil) != ErrShape {
			t.Fatal("accepted empty plan")
		}
	}
	p, err := PackPaint([]int8{1, 1, 1}, 1, 3, 1, 1, true)
	if err != nil {
		t.Fatal(err)
	}
	dst, b, w := make([]int32, 5), make([]int8, 13), make([]uint32, p.WorkLen4()+1)
	if p.MulZero4(dst[:3], b[:12], w) != ErrShape || p.MulZero4(dst, b[:12], w) != ErrShape ||
		p.MulZero4(dst[:4], b, w) != ErrShape || p.MulZero4(dst[:4], b[:11], w) != ErrShape ||
		p.MulZero4(dst[:4], b[:12], w[:p.WorkLen4()-1]) != ErrShape {
		t.Fatal("accepted invalid buffers")
	}
	w[len(w)-1] = 42
	if err := p.MulZero4(dst[:4], b[:12], w); err != nil || w[len(w)-1] != 42 {
		t.Fatal("extra workspace", err)
	}
}

func TestPaintZeroSelectorOffsets(t *testing.T) {
	a := makePaintExample()
	b := make([]int8, 4*128)
	for j := range b {
		b[j] = int8(29*j + j/7)
	}
	for _, compact := range []bool{false, true} {
		p, err := PackPaint(a, 3840, 128, 64, 56, compact)
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("compact=%v original selector address mod 4: %d",
			compact, uintptr(unsafe.Pointer(&p.rows[0]))&3)
		w := make([]uint32, p.WorkLen4()+1)
		if uintptr(unsafe.Pointer(&w[0]))&7 != 0 {
			w = w[1:]
		}
		ref, dst := make([]int32, p.Rows()*4), make([]int32, p.Rows()*4)
		if err := p.MulGo4(ref, b, w); err != nil {
			t.Fatal(err)
		}
		// Keep the table aligned and force all possible selector
		// alignments, regardless of the allocator's initial offset.
		buf := make([]byte, len(p.rows)+3)
		for off := range 4 {
			q := *p
			q.rows = buf[off : off+len(p.rows) : off+len(p.rows)]
			copy(q.rows, p.rows)
			clear(dst)
			if err := q.MulZero4(dst, b, w); err != nil || !slices.Equal(dst, ref) {
				t.Fatal(compact, off, err)
			}
		}
	}
}
