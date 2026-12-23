package cyclic

import (
	"math"
	"testing"
	"unsafe"
)

func TestFamily(t *testing.T) {
	x := []Pulse{{Step: 1, Width: 2, Inside: -1, Outside: 4}, {Step: 2, Width: 1, Inside: 7}}
	src := []int32{-1, -1, 4, 4, 7, 0, 7, 0}
	col := []int32{-1, 7, -1, 0, 4, 7, 4, 0}
	l, el := NewLeft(4, x)
	r, er := NewRight(4, x)
	a, ea := PackLeft(src, 2, 4)
	b, eb := PackRight(col, 4, 2)
	if el != nil || er != nil || ea != nil || eb != nil {
		t.Fatal(el, er, ea, eb)
	}
	clear(src)
	clear(col)
	clear(x)
	if unsafe.Sizeof(Pulse{}) != 20 || unsafe.Sizeof(signal{}) != 32 {
		t.Fatal("changed representation")
	}
	for _, f := range []*Family{l, r, a, b} {
		if f.Bytes() != 64 || f.peak != 7 || f.items[0].total != 6 || f.items[1].total != 7 {
			t.Fatal(f)
		}
	}
	for _, left := range []*Family{a, l} {
		for _, right := range []*Family{b, r} {
			p, e := Prepare(left, right)
			m, k, n := p.Dims()
			if e != nil || m != 2 || k != 4 || n != 2 {
				t.Fatal(p, m, k, n, e)
			}
			if z := testing.AllocsPerRun(100, func() { _, _ = Prepare(left, right) }); z != 0 {
				t.Fatal(z)
			}
		}
	}
}

func TestFamilyErrors(t *testing.T) {
	if _, err := PackLeft(nil, 4, 2); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PackLeft([]int32{1, 0, 0, 1, 1}, 2, 2); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PackRight([]int32{7}, math.MaxInt32, math.MaxInt32); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PackRight([]int32{1, 2, 3}, 3, 1); err != ErrPulse {
		t.Fatal(err)
	}
	if _, err := NewLeft(7, nil); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := NewRight(0, []Pulse{{}}); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := NewLeft(3, []Pulse{{Width: -1}}); err != ErrPulse {
		t.Fatal(err)
	}
	if _, err := NewRight(3, []Pulse{{Width: 4}}); err != ErrPulse {
		t.Fatal(err)
	}
	u := []Pulse{{Outside: math.MinInt32}}
	a, _ := NewLeft(2, u)
	b, _ := NewRight(2, u)
	c, _ := NewRight(3, u)
	for _, pair := range [][2]*Family{{a, a}, {b, b}, {a, c}, {a, nil}, {nil, b}, {b, a}, {a, new(Family)}} {
		p, err := Prepare(pair[0], pair[1])
		m, k, n := p.Dims()
		if err != ErrShape || m != 0 || k != 0 || n != 0 {
			t.Fatal(pair, p, err)
		}
	}
	if _, err := Prepare(a, b); err != ErrRange {
		t.Fatal(err)
	}
	zero, _ := NewRight(2, []Pulse{{Step: 0, Offset: 1, Width: 1, Inside: math.MinInt32}})
	if _, err := Prepare(a, zero); err != nil {
		t.Fatal(err)
	}
}
