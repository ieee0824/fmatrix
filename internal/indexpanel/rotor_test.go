//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe && rotorprobe)

package indexpanel

import (
	"slices"
	"testing"
)

// Exercise every possible selector in every field and every partial tail.
// Independent of the encoder's base function, an alternative address must
// name an actual zero, inside one of the allocated tables.
func TestRotorEveryField(t *testing.T) {
	const m = 259
	for width := 6; width <= 8; width++ {
		a := make([]int8, m*128)
		for i := range m {
			for k := range 128 {
				id := i
				if i >= 256 {
					id = i*(13+k/width) + 51
				}
				a[128*i+k] = int8(id >> (k % width) & 1)
			}
		}
		original := slices.Clone(a)
		for mode := RotorPositive; mode <= RotorTight; mode++ {
			if width == 8 && mode == RotorTight {
				continue
			}
			p, e := PackRotor(a, m, width, mode)
			if e != nil {
				t.Fatal(e)
			}
			bytes := [3]int{24, 20, 16}
			if mode == RotorTen {
				bytes = [3]int{28, 24, 24}
			}
			if mode == RotorTight {
				bytes = [3]int{22, 19, 16}
			}
			words := [3]int{1348, 2308, 4096}
			if p.Bytes() != m*bytes[width-6] || p.WorkLen4() != 2*words[width-6] || !slices.Equal(a, original) {
				t.Fatal("packing")
			}
			collisions := 0
			for i := range m {
				for g := range p.groups {
					start := g * width
					expected := 0
					for j := min(128, start+width) - 1; j >= start; j-- {
						expected = 2*expected + int(a[128*i+j])
					}
					pos := p.position(i, g)
					if pos < 0 || pos >= words[width-6] {
						t.Fatal("outside", width, mode, i, g, pos)
					}
					if pos == (g<<width)+expected {
						continue
					}
					span := 256
					if mode == RotorTen {
						span = 1024
					}
					if mode == RotorPositive || expected != 0 || (g<<width)%(2*span) != 0 || pos != (g<<width)+span {
						t.Fatal("not an empty alias", width, mode, i, g, pos)
					}
					collisions++
				}
			}
			if mode != RotorPositive && collisions == 0 {
				t.Fatal("missing zero alias")
			}
			checkRotor(t, p, a)
		}
	}
}

func checkRotor(t *testing.T, p *RotorPlan, a []int8) {
	t.Helper()
	code := slices.Clone(p.code)
	n := p.WorkLen4()
	buf := make([]uint32, n+4)
	dst := make([]int32, 4*p.m+2)
	dst[0], dst[len(dst)-1] = 17, -21
	y := dst[1 : len(dst)-1]
	right := make([]int8, 513)
	for phase := range 4 {
		off := phase % 2
		b := right[off : off+512]
		for i := range b {
			b[i] = []int8{127, -128, int8(i*137 + i/29), int8(i*11 + i/5)}[phase]
		}
		b0 := slices.Clone(right)
		for j := range buf {
			buf[j] = 0x31a25577
		}
		w := buf[2-off : n+2-off]
		if e := p.Mul4(y, b, w); e != nil {
			t.Fatal(e)
		}
		for i := range p.m {
			var want [4]int32
			for j, v := range a[i*128 : (i+1)*128] {
				for c := range 4 {
					want[c] += int32(v) * int32(b[4*j+c])
				}
			}
			if got := [4]int32(y[4*i:]); got != want {
				t.Fatal("answer", i, p.mode, p.width, got, want)
			}
		}
		if buf[1-off] != 0x31a25577 || buf[n+2-off] != 0x31a25577 || dst[0] != 17 || dst[len(dst)-1] != -21 ||
			!slices.Equal(code, p.code) || !slices.Equal(b0, right) {
			t.Fatal("corrupt")
		}
		if p.Mul4(y[1:], b, w) != ErrShape || p.Mul4(y, b[1:], w) != ErrShape || p.Mul4(y, b, w[1:]) != ErrShape {
			t.Fatal("shape")
		}
		if testing.AllocsPerRun(2, func() { p.Mul4(y, b, w) }) != 0 {
			t.Fatal("allocation")
		}
	}
}

func TestRotorShape(t *testing.T) {
	var p *RotorPlan
	if p.Mul4(nil, nil, nil) != ErrShape || (&RotorPlan{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("zero plan")
	}
	left := make([]int8, 128)
	for _, v := range []struct {
		m, w int
		mode RotorMode
	}{
		{0, 6, RotorBulk}, {1, 5, RotorShared}, {1, 8, RotorTight}, {1, 7, RotorTight + 1}, {2, 6, RotorTen}, {int(^uint(0) >> 1), 7, RotorPositive},
	} {
		if _, e := PackRotor(left, v.m, v.w, v.mode); e != ErrShape {
			t.Fatal("invalid")
		}
	}
	for _, x := range []int8{-1, 2} {
		left[127] = x
		if _, e := PackRotor(left, 1, 6, RotorTen); e != ErrShape {
			t.Fatal("nonbinary")
		}
	}
}
