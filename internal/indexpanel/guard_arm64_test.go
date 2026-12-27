//go:build !purego && (darwin || linux)

package indexpanel

import (
	"slices"
	"testing"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Any read past the final table, selector or operand faults on the next
// page. No Go pointers live inside these allocations.
func bounded[T byte | int8 | uint16 | int16 | int32 | uint32 | panel | colexOp](t *testing.T, input []T) []T {
	t.Helper()
	n := len(input) * int(unsafe.Sizeof(input[0]))
	size := unix.Getpagesize()
	end := (n + size - 1) / size * size
	mem, err := unix.Mmap(-1, 0, end+size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_PRIVATE|unix.MAP_ANON)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := unix.Munmap(mem); err != nil {
			t.Error(err)
		}
	})
	if err := unix.Mprotect(mem[end:], unix.PROT_NONE); err != nil {
		t.Fatal(err)
	}
	out := unsafe.Slice((*T)(unsafe.Pointer(&mem[end-n])), len(input))
	copy(out, input)
	return out
}

func TestElevenEndOfPage(t *testing.T) {
	for _, m := range []int{1, 2, 63, 64, 65, 1025} {
		c := bounded(t, quotaColumns(m))
		p, err := PackEleven(c, m, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		p.core.words = bounded(t, p.core.words)
		p.lo = bounded(t, p.lo)
		p.hi = bounded(t, p.hi)
		upper := bounded(t, p.upper[:])
		work := bounded(t, make([]uint32, p.WorkLen4()))
		dst := bounded(t, make([]int32, 4*m))
		b := bounded(t, make([]int8, 512))
		for j := range b {
			b[j] = int8(57*j + j/7)
		}
		p.core.fill(work, b, true)
		elevenRows(&dst[0], &b[0], &p.core.words[0], &work[0], m, &p.lo[0], &p.hi[0], &upper[0])
		want := make([]int32, len(dst))
		for i, x := range c {
			for j := range 4 {
				want[4*(i/16)+j] += int32(b[4*int(x)+j])
			}
		}
		if !slices.Equal(dst, want) {
			t.Fatal("guarded product", m)
		}
		o, err := PackOrderEleven(c, m, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		o.core.words = bounded(t, o.core.words)
		o.lo = bounded(t, o.lo)
		o.hi = bounded(t, o.hi)
		clear(dst)
		if err := o.Mul4(dst, b, work); err != nil || !slices.Equal(dst, want) {
			t.Fatal("guarded order", m, err)
		}
		a, err := PackTen(c, m, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		codes := bounded(t, a.base.core.words)
		lo := bounded(t, a.base.lo)
		meta := bounded(t, a.meta[:])
		left := bounded(t, a.left[:])
		right := bounded(t, a.right[:])
		clear(dst)
		tenRows(&dst[0], &b[0], &codes[0], &work[0], m, &lo[0], &meta[0], &left[0], &right[0], &upper[0])
		if !slices.Equal(dst, want) {
			t.Fatal("guarded ten", m)
		}
		for _, pairs := range []int{7, 8} {
			for _, narrow := range []bool{false, true} {
				q, err := PackNested(c, m, 128, 16, pairs, narrow)
				if err != nil {
					t.Fatal(err)
				}
				q.words = bounded(t, q.words)
				if narrow {
					q.lo = bounded(t, q.lo)
					q.hi = bounded(t, q.hi)
				}
				tmp := bounded(t, make([]uint32, q.WorkLen4()))
				clear(dst)
				if err := q.Mul4(dst, b, tmp); err != nil || !slices.Equal(dst, want) {
					t.Fatal("guarded nested", m, pairs, narrow, err)
				}
				ref := make([]uint32, len(tmp))
				q.fill(ref, b, false)
				if !slices.Equal(tmp, ref) {
					t.Fatal("nested right table", m, pairs)
				}
			}
		}
	}
}

func TestQuotaEndOfPage(t *testing.T) {
	for _, m := range []int{1, 7, 32, 129, 513} {
		cols := quotaColumns(m)
		d, err := DirectPositions16(cols, m, 128, 16)
		if err != nil {
			t.Fatal(err)
		}
		d.columns = bounded(t, d.columns)
		var h localRanks
		h.init()
		words := bounded(t, make([]uint32, 3*m))
		if !localCodes(&words[0], &d.columns[0], &h.label[0], &h.bias[0], m) {
			t.Fatal("local encoding", m)
		}
		local, err := PackQuotaLocal(cols, m, 128, 16)
		if err != nil || !slices.Equal(local.words, words) {
			t.Fatal("local words", m, err)
		}
		b := bounded(t, make([]int8, 512))
		for i := range b {
			b[i] = int8(131*i + i/7)
		}
		want := bounded(t, make([]int32, 4*m))
		if err := d.Mul4(want, b, nil); err != nil {
			t.Fatal(err)
		}
		for _, pairs := range []int{5, 6} {
			p, err := PackQuota(cols, m, 128, 16, pairs)
			if err != nil {
				t.Fatal(err)
			}
			p.words = bounded(t, p.words)
			dst := bounded(t, make([]int32, 4*m))
			w := bounded(t, make([]uint32, p.WorkLen4()))
			if err := p.Mul4(dst, b, w); err != nil || !slices.Equal(dst, want) {
				t.Fatal(m, pairs, err)
			}
			table := make([]uint32, len(w))
			p.fill(table, b, false)
			if !slices.Equal(w, table) {
				t.Fatal("table mismatch", m, pairs)
			}
		}
	}
}

func TestEndOfPage(t *testing.T) {
	for _, k := range []int{1, 2, 3, 4, 5, 8, 15, 16, 17, 31, 32, 128, 255, 256} {
		const m = 64
		a := make([]int8, m*k)
		for i := range m {
			for j := range k {
				if i%2 == 0 || j == k-1 {
					a[i*k+j] = 1
				}
			}
		}
		b := bounded(t, make([]int8, 4*k))
		for j := range b {
			b[j] = int8(71*j - 128)
		}
		dst := bounded(t, make([]int32, 4*m))
		for s := Minimum; s <= Bytes; s++ {
			p, err := Pack(a, m, k, s)
			if err != nil {
				t.Fatal(err)
			}
			p.panels = bounded(t, p.panels)
			p.index = bounded(t, p.index)
			w := bounded(t, make([]uint32, p.WorkLen4()))
			if err := p.Mul4(dst, b, w); err != nil || !slices.Equal(dst, reference(a, b, m, k)) {
				t.Fatal("panel", k, s, err)
			}
		}
		for j := range a {
			a[j] = 1
		}
		p, err := PackDirect(a, m, k)
		if err != nil {
			t.Fatal(err)
		}
		p.columns = bounded(t, p.columns)
		if err := p.Mul4(dst, b, nil); err != nil || !slices.Equal(dst, reference(a, b, m, k)) {
			t.Fatal("direct", k, err)
		}
	}
}

func TestTiledBounds(t *testing.T) {
	for _, m := range []int{257, 271, 272, 273, 287} {
		const k = 64
		a, cols := groupedInput(m, k, true)
		for layout := Overlap; layout <= Narrow; layout++ {
			q, _, err := PackTiled(cols, m, k, len(cols)/m, layout)
			if err != nil {
				t.Fatal(err)
			}
			p := q.(*tiled)
			p.p.index = bounded(t, p.p.index)
			p.p.panels = bounded(t, p.p.panels)
			p.order = bounded(t, p.order)
			b := bounded(t, make([]int8, 4*k))
			for j := range b {
				b[j] = int8(j*137 - 49)
			}
			dst := bounded(t, make([]int32, 4*m))
			work := bounded(t, make([]uint32, p.WorkLen4()))
			if err := p.Mul4(dst, b, work); err != nil || !slices.Equal(dst, reference(a, b, m, k)) {
				t.Fatal(m, layout, err)
			}
		}
	}
}

func TestMatchedBounds(t *testing.T) {
	for _, m := range []int{32, 33, 63, 64, 95} {
		cols := slices.Repeat(trapped, m)
		a := make([]int8, m*128)
		for i, j := range cols {
			a[(i/16)*128+int(j)] = 1
		}
		b := bounded(t, make([]int8, 512))
		for j := range b {
			b[j] = int8(113*j - 11)
		}
		dst := bounded(t, make([]int32, 4*m))
		for layout := MatchRows; layout <= MatchSingle; layout++ {
			p, err := PackMatched(cols, m, 128, 16, layout)
			if err != nil {
				t.Fatal(err)
			}
			p.body.index = bounded(t, p.body.index)
			p.body.panels = bounded(t, p.body.panels)
			p.extra = bounded(t, p.extra)
			work := bounded(t, make([]uint32, p.WorkLen4()))
			if err := p.Mul4(dst, b, work); err != nil || !slices.Equal(dst, reference(a, b, m, 128)) {
				t.Fatal(m, layout, err)
			}
		}
	}
}

func TestAdjacentEndOfPage(t *testing.T) {
	for _, m := range []int{1, 2, 3, 4, 7, 16, 63, 64, 65, 1025} {
		c := bounded(t, quotaColumns(m))
		p, err := PackAdjacent(c, m, 128, 16, false)
		if err != nil {
			t.Fatal(err)
		}
		words := bounded(t, make([]uint32, m*3))
		if !vectorAdjacent(words, c) || !slices.Equal(words, p.words) {
			t.Fatal("adjacent packing", m)
		}
		p.words = words
		b := bounded(t, make([]int8, 512))
		for j := range b {
			b[j] = int8(177*j + j/12)
		}
		w := bounded(t, make([]uint32, p.WorkLen4()))
		ref := make([]uint32, len(w))
		p.fill(ref, b, false)
		dst := bounded(t, make([]int32, 4*m))
		want := make([]int32, 4*m)
		for i, j := range c {
			for a := range 4 {
				want[i/16*4+a] += int32(b[4*int(j)+a])
			}
		}
		for s := range 3 {
			clear(dst)
			clear(w)
			if err := p.Schedule(s).Mul4(dst, b, w); err != nil || !slices.Equal(dst, want) || !slices.Equal(w, ref) {
				t.Fatal(m, s, err)
			}
		}
	}
}
