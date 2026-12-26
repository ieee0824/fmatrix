//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

// Direct expansion of the 40 disjoint triples, two auxiliary triples,
// a singleton and two links. Do not use the numeric table builder.
func codeRows(t *testing.T) ([]int8, []codeRow) {
	t.Helper()
	const m = 65536
	a := make([]int8, 128*m)
	flat := make([]codeRow, m)
	var hist [6]int
	for v := range m {
		r := a[128*v : 128*v+128]
		add := func(j int) {
			if r[j] != 0 {
				t.Fatalf("overlapping column %d at %04x", j, v)
			}
			r[j] = 1
		}
		entry := func(j int) {
			switch j {
			case 246:
				return
			case 253:
				add(126)
				return
			case 254:
				add(0)
				add(126)
				return
			case 255:
				add(3)
				add(126)
				return
			}
			base, off := 6+3*(j/6), j%6
			if j >= 247 {
				base, off = 3, j-247
			} else if j >= 240 {
				base, off = 0, j-240
			}
			if off < 3 {
				add(base + off)
			} else {
				add(base + (off+1)%3)
				add(base + (off+2)%3)
			}
		}
		x, y, bias := codeDecode(uint16(v))
		entry(x)
		entry(y)
		if bias&1 != 0 {
			add(127)
		}
		if bias&2 != 0 {
			add(1)
		}
		row := codeRow{128, 128, 128, 128, 128}
		d := 0
		for j, b := range r {
			if b != 0 {
				if d >= 5 {
					t.Fatalf("overfull %04x", v)
				}
				row[d] = byte(j)
				d++
			}
		}
		hist[d]++
		got, ok := codeEncode(row)
		if !ok || int(got) != v {
			t.Fatalf("inverse %04x %v -> %04x ok=%v", v, row, got, ok)
		}
		flat[v] = row
	}
	if hist != [6]int{1, 128, 8128, 24278, 24639, 8362} {
		t.Fatal(hist)
	}
	return a, flat
}

func codeCheck(t *testing.T, p *CodePlan, rows []codeRow, b []int8, off int) {
	t.Helper()
	m := len(rows)
	w := make([]uint32, p.WorkLen4()+2)
	dst := make([]int32, 4*m+2)
	for i := range w {
		w[i] = 0xdebace93
	}
	for i := range dst {
		dst[i] = 0x33333333
	}
	run := func() {
		if err := p.Mul4(dst[1:4*m+1:4*m+1], b, w[off:off+p.WorkLen4():off+p.WorkLen4()]); err != nil {
			t.Fatal(err)
		}
	}
	run()
	if dst[0] != 0x33333333 || dst[4*m+1] != 0x33333333 || off > 0 && w[0] != 0xdebace93 || w[off+p.WorkLen4()] != 0xdebace93 {
		t.Fatalf("guard corrupted mode=%d", p.Mode())
	}
	for i, row := range rows {
		var want [4]int32
		for _, j := range row {
			if j != 128 {
				for c := range 4 {
					want[c] += int32(b[int(j)*4+c])
				}
			}
		}
		if got := *(*[4]int32)(dst[1+4*i:]); got != want {
			t.Fatalf("mode=%d m=%d i=%d row=%v got=%v want=%v", p.Mode(), m, i, row, got, want)
		}
	}
	if m < 40 && testing.AllocsPerRun(3, run) != 0 {
		t.Fatal("allocated during product")
	}
}

func TestCode16Domain(t *testing.T) {
	a, rows := codeRows(t)
	rng := rand.New(rand.NewPCG(77, 101))
	for mode := CodeFlat; mode <= Code24; mode++ {
		p, err := PackCode16(a, len(rows), 128, mode, 0)
		if err != nil || p.Mode() != mode {
			t.Fatal(mode, err)
		}
		n, bad := p.Patches()
		if bad != 0 || (mode == Code16Side && n != 1463) || (mode != Code16Side && n != 0) {
			t.Fatal(mode, n, bad)
		}
		if mode == Code16 {
			for i := range rows {
				if binary.LittleEndian.Uint16(p.data[9+2*i:]) != uint16(i) {
					t.Fatal("changed ID", i)
				}
			}
		}
		if p.Bytes() != cap(p.data) {
			t.Fatal("retained excess capacity")
		}
		for trial := range 6 {
			b := make([]int8, 513)[trial&1:][:512]
			for i := range b {
				switch trial {
				case 0:
					b[i] = -128
				case 1:
					b[i] = 127
				case 2:
					b[i] = int8(255*(i%2) - 128)
				case 3:
					b[i] = int8(127 - 255*(i/4%2))
				default:
					b[i] = int8(rng.Uint32())
				}
			}
			codeCheck(t, p, rows, b, (trial>>1)&1)
		}
	}
}

func TestCode16WidthsAndPatches(t *testing.T) {
	a, rows := codeRows(t)
	b := make([]int8, 512)
	for i := range b {
		b[i] = int8(i*149 + i/5)
	}
	for _, m := range []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 15, 16, 17, 23, 31, 32, 33, 257} {
		sample := make([]int8, m*128)
		ref := make([]codeRow, m)
		for i := range m {
			v := []int{0, 0xffff, 0xf0f0, 0x0213, 0x1100, 0xffee, 0x1213, 0xa2a2, 0x4a4b}[i%9]
			copy(sample[128*i:], a[128*v:128*v+128])
			ref[i] = rows[v]
		}
		for _, patches := range []int{0, 1, m} {
			for i := range patches {
				row := sample[128*i : 128*i+128]
				clear(row)
				row[6], row[9], row[12] = 1, 1, 1
				ref[i] = codeRow{6, 9, 12, 128, 128}
			}
			for mode := CodeFlat; mode <= Code24; mode++ {
				p, err := PackCode16(sample, m, 128, mode, patches)
				if err != nil || p.Mode() != mode {
					t.Fatal(mode, err)
				}
				_, n := p.Patches()
				if mode > CodeWide && n != patches {
					t.Fatal(mode, n)
				}
				codeCheck(t, p, ref, b, 0)
				if patches == 0 || mode <= CodeWide {
					continue
				}
				q, err := PackCode16(sample, m, 128, mode, patches-1)
				if err != nil || q.Mode() != CodeWide {
					t.Fatal("fallback", mode, err)
				}
				codeCheck(t, q, ref, b, 1)
			}
		}
	}
}

func TestCode16Reject(t *testing.T) {
	a := make([]int8, 128)
	for _, arg := range []struct {
		m, k, limit int
		mode        CodeMode
	}{{0, 128, 1, Code16}, {1, 127, 1, Code16}, {2, 128, 1, Code16}, {1, 128, -1, Code16}, {1, 128, 0, Code24 + 1}} {
		if _, err := PackCode16(a, arg.m, arg.k, arg.mode, arg.limit); err != ErrShape {
			t.Fatal(arg)
		}
	}
	p, err := PackCode16(a, 1, 128, Code16, 0)
	if err != nil {
		t.Fatal(err)
	}
	w := make([]uint32, p.WorkLen4())
	b := make([]int8, 512)
	dst := make([]int32, 4)
	if p.Mul4(dst, b, w[1:]) != ErrShape || p.Mul4(dst[1:], b, w) != ErrShape || p.Mul4(dst, b[1:], w) != ErrShape {
		t.Fatal("short buffer")
	}
	for _, v := range []int8{-1, 2, 127} {
		a[0] = v
		if _, err := PackCode16(a, 1, 128, Code16, 0); err != ErrShape {
			t.Fatal(v)
		}
	}
	for j := range 6 {
		a[j] = 1
	}
	if _, err := PackCode16(a, 1, 128, Code16, 0); err != ErrShape {
		t.Fatal("degree")
	}
	if slices.Equal(a, make([]int8, 128)) {
		t.Fatal("input modified")
	}
}

func TestCode16Near(t *testing.T) {
	var seen [65536]bool
	direct, far := 0, 0
	var back [256]int
	for j := range 256 {
		back[codePhysical(j)] = j
	}
	for v := range 65536 {
		x, y, bias := codeDecode(uint16(v))
		i, j := codeNearEncode(x, y, bias)
		if i < 0 || j < 0 || i > 255 || j > 255 || seen[i|j<<8] {
			t.Fatal(v, i, j)
		}
		seen[i|j<<8] = true
		a, b, d := codeNearDecode(i, j)
		if a == i && b == j && ((i > j && d == 1) || (i <= j && d == 0)) {
			direct++
		} else if i-j > 4 || j-i > 4 {
			t.Fatal("remote special code", v)
		}
		if i-j > 4 || j-i > 4 {
			far++
		}
		a, b = back[a], back[b]
		// The two blade exchanges still encode the same three columns.
		if a > b {
			a, b = b, a
		}
		if a == 241 && b == 254 {
			a, b = 245, 253
		}
		if a == 248 && b == 255 {
			a, b = 252, 253
		}
		if d != bias || a != min(x, y) || b != max(x, y) {
			t.Fatalf("code=%x new=%x %d+%d+%d want %d+%d+%d", v, j<<8|i, a, b, d, x, y, bias)
		}
	}
	if direct != 64073 || far != 63252 {
		t.Fatal(direct, far)
	}
}

func TestCode16Slots(t *testing.T) {
	b := make([]int8, 512)
	for i := range b {
		b[i] = int8(i*151 - 128)
	}
	for d := 0; d <= 5; d++ {
		for _, m := range []int{1, 3, 7, 25, 256} {
			a := make([]int8, 128*m)
			want := make([]int32, 4*m)
			for i := range m {
				for j := 0; j < d-i%(d+1); j++ {
					v := (i + 127 - j*5) % 128
					a[128*i+v] = 1
					for c := range 4 {
						want[4*i+c] += int32(b[4*v+c])
					}
				}
			}
			p, err := PackCodeSlots(a, m, 128)
			if err != nil || p.Bytes() != 1+d*m || int(p.data[0]) != d {
				t.Fatal(m, d, err)
			}
			w := make([]uint32, p.WorkLen4())
			out := make([]int32, len(want))
			if p.Mul4(out, b, w) != nil || !slices.Equal(out, want) {
				t.Fatal("slots", d, m)
			}
			if p.Mul4(out[1:], b, w) != ErrShape || p.Mul4(out, b[1:], w) != ErrShape ||
				len(w) > 0 && p.Mul4(out, b, w[1:]) != ErrShape {
				t.Fatal("lengths")
			}
		}
	}
	a := make([]int8, 128)
	for j := range 6 {
		a[j] = 1
	}
	if _, err := PackCodeSlots(a, 1, 128); err != ErrShape {
		t.Fatal("long")
	}
	a[0] = -1
	if _, err := PackCodeSlots(a, 1, 128); err != ErrShape {
		t.Fatal("signed")
	}
}
