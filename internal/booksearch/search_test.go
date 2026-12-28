package booksearch

import (
	"encoding/binary"
	"math/rand"
	"reflect"
	"slices"
	"testing"
)

// A deliberately small row-by-row oracle. Recompute all frequencies after
// each substitution, without heap keys, sign masks or screening.
func scalar(a []int8, m int) []step {
	type col struct {
		v    []int8
		slot int
	}
	var cols []col
	var live [physical]bool
	for j := range width {
		v := make([]int8, m)
		for i := range m {
			v[i] = a[width*i+j]
			live[j] = live[j] || v[i] != 0
		}
		if live[j] {
			cols = append(cols, col{v, j})
		}
	}
	peak := width
	var result []step
	for len(result) < maxSteps {
		best, x, y, sign := 2, 0, 0, int8(1)
		for i, c := range cols {
			if c.v == nil {
				continue
			}
			for j := i + 1; j < len(cols); j++ {
				d := cols[j]
				if d.v == nil {
					continue
				}
				plus, minus := 0, 0
				for k, v := range c.v {
					switch v * d.v[k] {
					case 1:
						plus++
					case -1:
						minus++
					}
				}
				if plus > best {
					best, x, y, sign = plus, i, j, 1
				}
				if minus > best {
					best, x, y, sign = minus, i, j, -1
				}
			}
		}
		if best < 3 {
			break
		}
		v := make([]int8, m)
		u, w := cols[x], cols[y]
		for i, s := range u.v {
			if s*w.v[i] == sign {
				v[i] = s
				u.v[i], w.v[i] = 0, 0
			}
		}
		for _, id := range []int{x, y} {
			src := &cols[id]
			if !slices.ContainsFunc(src.v, func(x int8) bool { return x != 0 }) {
				live[src.slot] = false
				src.v = nil
			}
		}
		z := slices.Index(live[:], false)
		if z < 0 {
			break
		}
		live[z] = true
		peak = max(peak, z+1)
		word := uint32(u.slot|w.slot<<9) | uint32(z)<<23
		if sign == -1 {
			word |= 1 << 19
		}
		result = append(result, step{word, uint16(best), uint16(peak)})
		cols = append(cols, col{v, z})
	}
	return result
}

func TestAgainstScalar(t *testing.T) {
	rng := rand.New(rand.NewSource(731))
	var w Workspace
	for _, m := range []int{1, 2, 3, 5, 7, 13, 32, 63, 64, 65, 127, 128, 129, 193} {
		for sample := range 5 {
			a := make([]int8, width*m)
			order := rng.Perm(width)[:8]
			for i := range m {
				for j, k := range order {
					v := int8(rng.Intn(3) - 1)
					if sample == 0 && j > 0 {
						v = -a[i*width+order[j-1]]
					}
					a[i*width+k] = v
				}
			}
			saved := slices.Clone(a)
			want := scalar(a, m)
			p, err := w.Search(a, m)
			got := w.steps[:w.Stats().Steps]
			if err != nil || !slices.Equal(got, want) {
				t.Fatalf("m=%d sample=%d got %v want %v err=%v", m, sample, got, want, err)
			}
			q, err := w.SearchAll(a, m, nil)
			if err != nil || !reflect.DeepEqual(p, q) || !slices.Equal(a, saved) {
				t.Fatal("all-pairs", m, sample)
			}
		}
	}
}

func TestDistances(t *testing.T) {
	// Include singleton and doubleton symbols. Both fall below the
	// discovery threshold but their initial distances are still required.
	const m = 67
	a := make([]int8, m*width)
	r := rand.New(rand.NewSource(119))
	for i := range m {
		for j := 1; j < width; j++ {
			if j > 2 || i < j {
				a[i*width+j] = int8(2*r.Intn(2) - 1)
			}
		}
	}
	var w Workspace
	var dist [8128]uint16
	p, err := w.SearchDistances(a, m, &dist)
	if err != nil || w.Stats().Initial != len(dist) {
		t.Fatal(err, w.Stats())
	}
	for j := 1; j < width; j++ {
		for k := 0; k < j; k++ {
			equal, opposite := 0, 0
			for i := range m {
				x, y := a[i*width+j], a[i*width+k]
				if x != y {
					equal++
				}
				if x != -y {
					opposite++
				}
			}
			if d := int(dist[j*(j-1)/2+k]); d != min(equal, opposite) {
				t.Fatal(j, k, d, equal, opposite)
			}
		}
	}
	if q, err := w.Search(a, m); err != nil || !reflect.DeepEqual(p, q) || w.Stats().Initial != 125*124/2 {
		t.Fatal("initial threshold affected result", err, w.Stats())
	}
}

func TestTieAndReuse(t *testing.T) {
	// The same pair scores 5 for addition and 5 for subtraction. Both
	// updates must survive even though there is only one key per pair.
	a := make([]int8, width*10)
	for i := range 10 {
		a[i*width], a[i*width+1] = 1, 1
		if i >= 5 {
			a[i*width+1] = -1
		}
	}
	var w Workspace
	p, err := w.Search(a, 10)
	v := p.Plain2.Program
	if err != nil || len(v) != 8 || binary.LittleEndian.Uint32(v) != 1<<9|2<<23 || binary.LittleEndian.Uint32(v[4:]) != 1<<9|1<<19 {
		t.Fatalf("sign tie %x %v", v, err)
	}
	before := slices.Clone(v)
	// Physical column 0 receives (0,2). Older logical column 5 remains the
	// left operand even when the other term occupies a lower slot.
	clear(a)
	for i := range 10 {
		a[i*width], a[i*width+2], a[i*width+5] = 1, 1, -1
	}
	q, err := w.Search(a, 10)
	if err != nil || !slices.Equal(v, before) || len(q.Plain2.Program) != 8 ||
		binary.LittleEndian.Uint32(q.Plain2.Program[4:]) != 5|1<<19 {
		t.Fatalf("reversed slots %x %v", q.Plain2.Program, err)
	}
}

func TestPrefix(t *testing.T) {
	row := make([]step, 10)
	for i := range row {
		row[i] = step{0, 3, 128}
	}
	row[0].hits = 5
	// 4*14 = 11*4 + 2 + 10: the nonempty plain ties the empty
	// prefix, while dual pays one more instruction.
	if len(choose(row[:4], 10, 100, 256, false).Program) != 16 || len(choose(row[:4], 10, 100, 256, true).Program) != 0 {
		t.Fatal("empty tie")
	}
	row[0].hits = 6
	for _, q := range []struct{ n, kept int }{{8, 8}, {9, 8}, {10, 10}} {
		if len(choose(row[:q.n], 10, 100, 256, false).Program) != 4*q.kept {
			t.Fatal("batch boundary", q)
		}
	}
	row[7].peak = 257
	if len(choose(row, 10, 100, 256, false).Program) != 28 {
		t.Fatal("first overflowing destination")
	}
}

func TestMaximalCount(t *testing.T) {
	const m = 4096
	a := make([]int8, width*m)
	for i := range m {
		for j := range width {
			a[i*width+j] = 1 - 2*int8((i+j)&1)
		}
	}
	var w Workspace
	p, err := w.Search(a, m)
	if err != nil || p.Nonzero != width*m || p.Zero != 0 || w.Stats().Steps != 127 {
		t.Fatal(err, w.Stats())
	}
	for _, q := range []Plan{p.Plain2, p.Plain4, p.PDual2, p.PDual4} {
		if len(q.Program) != 4*127 || q.Terms != m || q.Slots != 128 {
			t.Fatal("4096 hits", q.Terms, q.Slots)
		}
	}
}

func TestInvalidAndEmpty(t *testing.T) {
	var w Workspace
	for _, m := range []int{-1, 0, 1, 4097} {
		if _, e := w.Search(nil, m); e != ErrInput {
			t.Fatal("size", m)
		}
	}
	var a [width]int8
	for _, bad := range []int8{-128, -2, 2, 127} {
		a[127] = bad
		if _, e := w.Search(a[:], 1); e != ErrInput {
			t.Fatal("trit", bad)
		}
	}
	clear(a[:])
	p, e := w.Search(a[:], 1)
	if e != nil || p.Nonzero != 0 || p.Zero != 1 || p.Plain4.Size != 2 || p.PDual2.Size != 1 || w.Stats().Steps != 0 {
		t.Fatal("empty row", p, e)
	}
}

func TestStepLimit(t *testing.T) {
	// Repeating each row three times leaves usable matches even when only
	// one distinct row contains the pair. This exercises the final key.
	const m = 3 * 36
	a := make([]int8, width*m)
	r := rand.New(rand.NewSource(913))
	for j := 0; j < len(a); j += 3 * width {
		for i := 0; i < width; i++ {
			v := int8(1 - 2*r.Intn(2))
			a[j+i], a[j+width+i], a[j+2*width+i] = v, v, v
		}
	}
	var w Workspace
	p, e := w.Search(a, m)
	if e != nil || w.Stats().Steps != maxSteps {
		t.Fatal("failed to cover final creation ID", w.Stats(), e)
	}
	if q, e := w.SearchAll(a, m, nil); e != nil || !reflect.DeepEqual(p, q) {
		t.Fatal("last step", e)
	}
}

func TestSearch2(t *testing.T) {
	var small, full Workspace
	check := func(a []int8, shortens bool) Plans {
		t.Helper()
		m := len(a) / width
		p, err := full.Search(a, m)
		if err != nil {
			t.Fatal(err)
		}
		trace := full.steps[:full.Stats().Steps]
		n := slices.IndexFunc(trace, func(s step) bool { return s.peak > 256 })
		if (n >= 0) != shortens {
			t.Fatal("unexpected slot pressure", n)
		}
		if n < 0 {
			n = len(trace)
		}
		p.Plain4, p.PDual4 = Plan{}, Plan{}
		q, err := small.Search2(a, m, nil)
		if err != nil || !reflect.DeepEqual(q, p) || small.Stats().Steps != n || !slices.Equal(trace[:n], small.steps[:n]) {
			t.Fatal("2 KiB prefix", err, n, small.Stats())
		}
		return q
	}
	r := rand.New(rand.NewSource(1437))
	dense := make([]int8, 193*width)
	for i := range dense {
		dense[i] = int8(r.Intn(3) - 1)
	}
	check(dense, true)
	if cap(small.data) != 256*((193+63)/64) {
		t.Fatal("retained 4 KiB storage")
	}
	check(make([]int8, width), false)
	tiny := make([]int8, width*2)
	tiny[0], tiny[1], tiny[128], tiny[129] = 1, 1, 1, 1
	if p := check(tiny, false); len(p.Plain2.Program) != 0 || p.Plain2.Terms != 4 {
		t.Fatal("two hits")
	}
	// A genuine tie with no updates, with later writes targeting retired
	// physical positions unrelated to either source.
	tie := make([]int8, 14*width)
	row := 0
	for j, f := range []int{5, 3, 3, 3} {
		for range f {
			tie[width*row+2*j], tie[width*row+2*j+1] = 1, -1
			row++
		}
	}
	p := check(tie, false)
	if len(p.Plain2.Program) != 16 || len(p.PDual2.Program) != 0 || p.Plain2.Terms != 14 ||
		binary.LittleEndian.Uint32(p.Plain2.Program[4:])>>23 != 1 {
		t.Fatal("slot reuse and tie", p)
	}
	if _, err := small.Search2(tiny, 1, nil); err != ErrInput {
		t.Fatal(err)
	}
}
