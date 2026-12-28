package ternary

import (
	"encoding/binary"
	"fmt"
	"slices"
	"testing"

	"fmatrix/internal/tritparent"
)

func TestParentsAreLocalToTheInnerTile(t *testing.T) {
	// At the first position only row 0 is active. In the second tile
	// the two rows are identical, and referring to row 0 saves two IDs.
	// A reconstruction from an already aggregated output would yield 3,3.
	const m, k = 2, 256
	a := make([]int8, m*k)
	for _, j := range []int{0, 128, 129, k + 128, k + 129} {
		a[j] = 1
	}
	p, err := Pack(a, m, k, Options{Strategy: Fixed})
	if err != nil {
		t.Fatal(err)
	}
	slice, rows, _ := p.panel(a, 1, make([]int8, m*128))
	var w tritparent.Workspace
	refs, err := w.Search(slice, rows)
	if err != nil || binary.LittleEndian.Uint16(refs.Ref2.Hints[2:]) != 1 {
		t.Fatal("lost parent", err, refs.Ref2)
	}
	for _, n := range []string{"ref2", "ref4", "escaperef"} {
		info := map[string]tritparent.Plan{"ref2": refs.Ref2, "ref4": refs.Ref4, "escaperef": refs.EscapeRef}[n]
		c := candidate{method: n, size: info.Left, table: info.Table, parent: info.Hints}
		b, err := c.pack(slice, rows)
		if err != nil {
			t.Fatal(n, err)
		}
		p.blocks[1] = b
		p.work = info.Table / 4
		for _, n := range []int{1, 4, 5} {
			right := make([]int8, k*n)
			for j := range right {
				right[j] = 1
			}
			s, _ := p.Sizes(n)
			dst := make([]int32, m*n)
			if err := p.Mul(dst, right, n, s.Make()); err != nil {
				t.Fatal(err)
			}
			for i, v := range dst {
				if v != int32(3-i/n) {
					t.Fatal(n, i, v)
				}
			}
		}
	}
}

func TestWideReferencesAndBudget(t *testing.T) {
	const m, k = 257, 387
	r := values(128*14, true, 456)
	a := make([]int8, m*k)
	for i := range m {
		for j := range 3 {
			period := j + 1
			d := a[k*i+128*j:]
			copy(d[:128], r[128*(i%period):])
			if i%7 == 6 {
				d[(i+16*j)%128] = 1
			}
		}
		a[k*i+k-1] = int8(i%3) - 1
	}
	for _, cap := range []int{2048, 4096} {
		for _, strategy := range []Strategy{Reuse, Pooled} {
			o := Options{Strategy: strategy, TableBytes: cap, Frontier: 1}
			p, e := Pack(a, m, k, o)
			if e != nil {
				t.Fatal(e)
			}
			layout(t, p, o)
			for _, n := range []int{1, 4, 10} {
				product(t, p, a, n)
			}
		}
	}
}

func TestCornerProduct(t *testing.T) {
	// Signed accumulation across many tiles must widen before addition.
	const m, k, n = 3, 2051, 5
	a := make([]int8, m*k)
	for i := range a {
		if i/k == 0 {
			a[i] = -1
		} else if i/k == 1 {
			a[i] = 1
		}
	}
	right := make([]int8, k*n)
	for i := range right {
		right[i] = -128
	}
	for _, mode := range []Strategy{Auto, Vector, Fixed, Reuse, Pooled} {
		p, e := Pack(a, m, k, Options{Strategy: mode})
		if e != nil {
			t.Fatal(e)
		}
		s, _ := p.Sizes(n)
		z := make([]int32, m*n)
		if p.Mul(z, right, n, s.Make()) != nil || !slices.Equal(z, direct(a, right, m, k, n)) {
			t.Fatal(mode, z)
		}
	}
}

func TestTieAndGlobalSlack(t *testing.T) {
	var v candidates
	for _, c := range []candidate{
		{method: "a", size: 16, price: 8, table: 2048},
		{method: "b", size: 16, price: 8, table: 1024},
		{method: "c", size: 14, price: 9},
		{method: "d", size: 22, price: 10},
	} {
		v = v.keep(c)
	}
	if len(v) != 2 || v.best().method != "b" {
		t.Fatal(v)
	}
}

func ExamplePack() {
	a := []int8{1, 0, -1, 0, -1, 1}
	p, err := Pack(a, 2, 3, Options{})
	if err != nil {
		panic(err)
	}
	sizes, err := p.Sizes(2)
	if err != nil {
		panic(err)
	}
	work := sizes.Make()
	b := []int8{3, 4, 1, -2, 7, 1}
	dst := make([]int32, 4)
	if err = p.Mul(dst, b, 2, work); err != nil {
		panic(err)
	}
	fmt.Println(dst)
	// Output: [-4 3 6 3]
}

func TestStagingZero(t *testing.T) {
	const m, k = 19, 257
	a := make([]int8, m*k)
	a[k-1], a[m*k-1] = 1, -1
	p, err := Pack(a, m, k, Options{Rows: 8})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{4, 5} {
		s, err := p.Sizes(n)
		// Two leading zero tiles and an entirely empty row tile.
		// Only the final column is active.
		if err != nil || n == 4 && (s.Right != 0 || s.Output != 0) ||
			n != 4 && (s.Right > 4 || s.Output > 32) {
			t.Fatal(err, n, s)
		}
		product(t, p, a, n)
	}
}

func TestFixedCrossovers(t *testing.T) {
	// 30 literals fit exactly. Five digits save four instructions per
	// row but pay for a table and for partial groups of eight rows.
	a := make([]int8, 4096*128)
	for i := range 4096 {
		for j := range 32 {
			if j%16 < 15 {
				a[128*i+4*j] = 1
			}
		}
	}
	for m := 4055; m <= 4096; m++ {
		p, err := Pack(a[:m*128], m, 128, Options{Strategy: Fixed})
		if err != nil {
			t.Fatal(err)
		}
		want := "raw"
		if m%8 == 0 {
			want = "five4"
		}
		x, _ := p.Tile(0)
		if x.Method != want {
			t.Fatal(m, x, want)
		}
		if m == 4056 || m == 4057 {
			product(t, p, a[:m*128], 4)
		}
	}
}

func TestShortPanels(t *testing.T) {
	const m = 4097
	for _, k := range []int{128, 256, 384} {
		a := values(m*k, true, uint64(k))
		if k == 384 {
			for i := range m {
				h := i * k
				if i < m-1 {
					h += 128
				}
				clear(a[h : h+128])
			}
		}
		p, e := Pack(a, m, k, Options{Strategy: Vector})
		if e != nil {
			t.Fatal(e)
		}
		for _, n := range []int{1, 2, 5, 6, 9, 10} {
			s, e := p.Sizes(n)
			if e != nil {
				t.Fatal(e)
			}
			if n <= 2 {
				want := 0
				if k > 128 {
					want = n * 4096
				}
				if s != (Sizes{Output: want}) {
					t.Fatal(k, n, s)
				}
			}
			product(t, p, a, n)
			w := s.Make()
			z := make([]int32, m*n)
			b := values(k*n, false, uint64(n))
			if got := testing.AllocsPerRun(6, func() {
				if err := p.Mul(z, b, n, w); err != nil {
					panic(err)
				}
			}); got != 0 {
				t.Fatal(k, n, got)
			}
		}
	}
}

func TestRowPartition(t *testing.T) {
	const m = 4097
	a := make([]int8, m*128)
	for i := range m {
		a[128*i] = 1
		if i < 2049 {
			for j := 0; j < 128; j++ {
				a[i*128+j] = int8(1 - 2*(j%2))
			}
		}
	}
	for _, q := range []struct {
		rows, table, size int
		cost              int64
	}{
		{4096, 2048, 106499, 622792}, {4096, 4096, 106499, 561014},
		{2049, 2048, 47124, 286844}, {2049, 4096, 47124, 258062},
	} {
		p, e := Pack(a, m, 128, Options{Strategy: Fixed, Rows: q.rows, TableBytes: q.table})
		if e != nil {
			t.Fatal(e)
		}
		if p.Tiles() != 2 || p.Bytes() != q.size || p.cost != q.cost {
			t.Fatal(q, p.Bytes(), p.cost)
		}
		product(t, p, a, 4)
	}
}

func TestShortTail(t *testing.T) {
	for _, k := range []int{1, 96, 129, 255, 257} {
		const m = 509
		packed := values(m*k, true, uint64(k*19))
		p, e := Pack(packed, m, k, Options{Strategy: Vector})
		if e != nil {
			t.Fatal(e)
		}
		s, e := p.Sizes(2)
		if e != nil {
			t.Fatal(e)
		}
		want := m
		if k >= 256 {
			want = 2 * m
		}
		if s.Right != k%128 || s.Output != want || s.Table > 1024 {
			t.Fatal(k, s)
		}
		for _, n := range []int{1, 2, 4, 5, 6, 10} {
			product(t, p, packed, n)
		}
	}
}

func TestMenuAllocation(t *testing.T) {
	// Candidate indices refer to the caller's lists even after the
	// solver permutes its search order. Budget includes a compact tail.
	menus := []menu{
		{1, candidates{{size: 1773, price: 13833}, {size: 1973, price: 12774}, {size: 2633, price: 10842}}},
		{2, candidates{{size: 13234, price: 84223}, {size: 30736, price: 68648}}},
	}
	for _, q := range []struct {
		budget, cost, left int
		choice             []int
	}{
		{32576, 82481, 32509, []int{0, 1}},
		{32708, 82481, 32509, []int{0, 1}},
		{32709, 81422, 32709, []int{1, 1}},
		{33369, 79490, 33369, []int{2, 1}},
	} {
		for _, w := range []int{0, 16} {
			win, e := allocate(menus, int64(q.budget), w)
			if e != nil || !win.Exact || win.Cost != int64(q.cost) || win.Bytes != int64(q.left) || !slices.Equal(win.Choice, q.choice) {
				t.Fatal(q, w, win, e)
			}
		}
	}
}
