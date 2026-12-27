//go:build !armprobe || paintprobe

package indexpanel

import (
	"math"
	"slices"
	"testing"
)

func checkPick(t *testing.T, a []int8, k, left, right int, packed bool) {
	t.Helper()
	m := len(a) / k
	input := slices.Clone(a)
	p, err := PackPick(input, m, k, left, right, packed)
	if err != nil {
		t.Fatalf("m=%d k=%d left=%d right=%d packed=%v: %v", m, k, left, right, packed, err)
	}
	clear(input)
	stride := 3
	if packed {
		stride = 2
	}
	if p.Bytes() != stride*m || p.WorkLen4() != 0 {
		t.Fatalf("packed=%v m=%d: %d bytes, work %d", packed, m, p.Bytes(), p.WorkLen4())
	}
	// Offset both slices, cap them at the real end and guard the stores.
	src := make([]int8, 4*k+2)
	b := src[1 : 4*k+1 : 4*k+1]
	for j := range k {
		b[4*j], b[4*j+1] = -128, 127
		b[4*j+2], b[4*j+3] = int8(47*j-77), int8(123*j+11)
	}
	before := slices.Clone(src)
	want := make([]int32, 4*m)
	for pos, v := range a {
		if v != 0 {
			for lane := range 4 {
				want[4*(pos/k)+lane] += int32(v) * int32(b[4*(pos%k)+lane])
			}
		}
	}
	buf := make([]int32, 4*m+2)
	out := buf[1 : 4*m+1 : 4*m+1]
	for mode, mul := range []func([]int32, []int8, []uint32) error{p.MulGo4, p.Mul4} {
		for i := range buf {
			buf[i] = math.MaxInt32
		}
		if err := mul(out, b, nil); err != nil {
			t.Fatal(err)
		}
		if buf[0] != math.MaxInt32 || buf[len(buf)-1] != math.MaxInt32 || !slices.Equal(src, before) {
			t.Fatalf("guard or right operand changed: mode=%d packed=%v m=%d", mode, packed, m)
		}
		for i, v := range out {
			if v != want[i] {
				t.Fatalf("mode=%d packed=%v m=%d shape=%d/%d/%d row=%d lane=%d: got %d want %d",
					mode, packed, m, left, right, k-left-right, i/4, i%4, v, want[i])
			}
		}
	}
}

func TestPickGroups(t *testing.T) {
	for _, dims := range [][3]int{
		{1, 1, 0}, {64, 64, 0}, {64, 56, 8}, {64, 49, 15},
		{1, 1, 126}, {65, 1, 62}, {1, 65, 62}, {65, 48, 7}, {17, 32, 63},
	} {
		left, right, colours := dims[0], dims[1], dims[2]
		k := left + right + colours
		a := make([]int8, 16*k)
		for i := range 16 {
			row := a[i*k : (i+1)*k]
			x, y := (i*19)%left, (i*13)%right
			if i == 4 || i == 5 {
				x, y = left-1, right-1
			}
			row[x], row[left+y] = 1, 1
			// One plain block, one mixed, one fully coloured, one plain.
			if colours > 0 && i >= 4 && i < 12 && i != 6 {
				c := i % colours
				if i == 4 || i == 5 {
					c = colours - 1
				}
				row[left+right+c] = 1
			}
		}
		for m := 1; m <= 16; m++ {
			for _, packed := range []bool{false, true} {
				checkPick(t, a[:m*k], k, left, right, packed)
			}
		}
	}
}

func TestPickAllTriples(t *testing.T) {
	// This also includes different colours on the very same pair.
	// There is no consistency or uniqueness assumption on the rows.
	const k = 128
	a := make([]int8, 64*56*9*k)
	for i := range 64 * 56 * 9 {
		row := a[i*k : (i+1)*k]
		row[(i/9)%64], row[64+i/(9*64)] = 1, 1
		if c := i % 9; c != 0 {
			row[119+c] = 1
		}
	}
	for _, packed := range []bool{false, true} {
		checkPick(t, a, k, 64, 56, packed)
	}
}

func TestPickLong(t *testing.T) {
	// Neither the stored row count nor the block count is uint16.
	const m = 4*65536 + 1
	a := make([]int8, 3*m)
	for i := range m {
		a[3*i], a[3*i+1], a[3*i+2] = 1, 1, int8(i&1)
	}
	for _, packed := range []bool{false, true} {
		checkPick(t, a, 3, 1, 1, packed)
	}
}

func TestPickWire(t *testing.T) {
	a := make([]int8, 3*128)
	a[0], a[64] = 1, 1
	a[128+63], a[128+119], a[128+127] = 1, 1, 1
	a[256+32], a[256+64], a[256+120] = 1, 1, 1
	for i, want := range [][]byte{
		{0, 64, 0, 63, 119, 127, 32, 64, 120},
		{0, 0, 0xff, 0x8d, 0x20, 0x10},
	} {
		p, err := PackPick(a, 3, 128, 64, 56, i != 0)
		if err != nil || !slices.Equal(p.code, want) {
			t.Fatalf("format %d: plan %v err %v, want %v", i, p, err, want)
		}
	}
}

func TestPickShape(t *testing.T) {
	for _, packed := range []bool{false, true} {
		for _, a := range [][]int8{
			{1, 0, 1, 0, 0}, {1, 0, 1, 0, 0, 0, 0},
			{0, 0, 1, 0, 0, 0}, {1, 0, 0, 0, 1, 0},
			{1, 1, 1, 0, 0, 0}, {1, 0, 1, 1, 0, 0}, {1, 0, 1, 0, 1, 1},
			{1, 0, 1, 0, -1, 0}, {2, 0, 1, 0, 0, 0},
		} {
			if p, err := PackPick(a, 1, 6, 2, 2, packed); p != nil || err != ErrShape {
				t.Fatal(a, p, err)
			}
		}
		for _, d := range [][4]int{
			{0, 2, 1, 1}, {-1, 2, 1, 1}, {math.MaxInt, 2, 1, 1},
			{1, 0, 1, 1}, {1, 129, 1, 1}, {1, 2, 0, 1}, {1, 2, 1, 0},
			{1, 2, 1, 2}, {1, 2, math.MaxInt, 1}, {1, 2, 1, math.MaxInt},
		} {
			if p, err := PackPick([]int8{1, 1}, d[0], d[1], d[2], d[3], packed); p != nil || err != ErrShape {
				t.Fatal(d, p, err)
			}
		}
		p, err := PackPick([]int8{1, 1}, 1, 2, 1, 1, packed)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []*PickPlan{nil, {}, p} {
			for _, mul := range []func([]int32, []int8, []uint32) error{q.Mul4, q.MulGo4} {
				for _, d := range [][2]int{{3, 8}, {5, 8}, {4, 7}, {4, 9}} {
					if err := mul(make([]int32, d[0]), make([]int8, d[1]), nil); err != ErrShape {
						t.Fatal(d, err)
					}
				}
			}
		}
	}
	// A single observed row fits, but a complete 6+6+6 field layout does not.
	a := make([]int8, 128)
	a[0], a[40] = 1, 1
	checkPick(t, a, 128, 40, 40, false)
	if p, err := PackPick(a, 1, 128, 40, 40, true); p != nil || err != ErrShape {
		t.Fatal(p, err)
	}
}
