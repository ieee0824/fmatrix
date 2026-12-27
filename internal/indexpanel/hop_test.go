//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && hopprobe)

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestHopEncoding(t *testing.T) {
	rng := rand.New(rand.NewPCG(128, 20261228))
	const m = 259
	for width, words := range map[int]int{4: 512, 6: 1348, 7: 2308, 8: 4096} {
		a := make([]int8, m*128)
		for i := range a {
			switch i / 128 {
			case 0: // zero
			case 1:
				a[i] = 1
			case 2:
				a[i] = int8((i % 128) / width & 1)
			default:
				a[i] = int8(rng.IntN(2))
			}
		}
		left := slices.Clone(a)
		for mode := HopStep; mode <= HopAddress; mode++ {
			p, e := PackHop(a, m, width, mode)
			if width == 8 && (mode == HopDelta || mode == HopPair) {
				if p != nil || e != ErrShape {
					t.Fatal("511 cannot fit")
				}
				continue
			}
			n := (127 / width) + 1
			length := m * n
			if mode == HopAddress {
				length *= 2
			}
			if e != nil || p.Bytes() != length || p.WorkLen4() != words*2 || !slices.Equal(a, left) {
				t.Fatal("plan", width, mode, e)
			}
			if mode == HopDelta {
				scale := 1
				if width == 4 {
					scale = 8
				}
				// Row 2 alternates all-zero and all-one fields.
				if int(p.code[2*n+1]) != scale*((2<<width)-1) || int(p.code[2*n+2]) != scale {
					t.Fatal("delta extremes", width, p.code[2*n:2*n+3])
				}
			}
			checkHop(t, p, a)
		}
	}
}

func checkHop(t *testing.T, p *HopPlan, a []int8) {
	t.Helper()
	code := slices.Clone(p.code)
	dst := make([]int32, 4*p.m+2)
	y := dst[1 : len(dst)-1]
	dst[0], dst[len(dst)-1] = 19, -8
	src := make([]int8, 513)
	tmp := make([]uint32, p.WorkLen4()+4)
	for round := range 4 {
		// Exercise both a natural base and an offset base, and both
		// signed endpoints. Retain the same left plan for a new right.
		b := src[round&1 : 512+(round&1)]
		for i := range b {
			b[i] = []int8{-128, 127, int8(i*117 + i/9), int8(i*19 + i/7)}[round]
		}
		saved := slices.Clone(src)
		for i := range tmp {
			tmp[i] = 0x7731a521
		}
		off := 2 - round%2
		w := tmp[off : off+p.WorkLen4()]
		if err := p.Mul4(y, b, w); err != nil {
			t.Fatal(err)
		}
		for i := range p.m {
			var want [4]int32
			for j, x := range a[i*128 : (i+1)*128] {
				for d := range 4 {
					want[d] += int32(x) * int32(b[4*j+d])
				}
			}
			if got := [4]int32(y[4*i:]); got != want {
				t.Fatal(p.width, p.mode, round, i, got, want)
			}
		}
		if dst[0] != 19 || dst[len(dst)-1] != -8 || tmp[off-1] != 0x7731a521 || tmp[off+len(w)] != 0x7731a521 ||
			!slices.Equal(saved, src) || !slices.Equal(code, p.code) {
			t.Fatal("write beyond output")
		}
		if p.Mul4(y[1:], b, w) != ErrShape || p.Mul4(y, b[1:], w) != ErrShape || p.Mul4(y, b, w[1:]) != ErrShape {
			t.Fatal("bounds")
		}
		if testing.AllocsPerRun(2, func() { p.Mul4(y, b, w) }) != 0 {
			t.Fatal("allocation")
		}
	}
}

func TestHopShape(t *testing.T) {
	row := make([]int8, 128)
	for _, v := range []struct {
		a    []int8
		m, w int
		mode HopMode
	}{
		{row, 0, 4, HopStep}, {row, 1, 5, HopLead}, {row[:127], 1, 6, HopPair}, {row, 1, 7, HopAddress + 1},
		{row, int(^uint(0) >> 1), 6, HopPair},
	} {
		if p, e := PackHop(v.a, v.m, v.w, v.mode); p != nil || e != ErrShape {
			t.Fatal("shape")
		}
	}
	for _, x := range []int8{-1, 2} {
		row[127] = x
		if _, e := PackHop(row, 1, 7, HopPair); e != ErrShape {
			t.Fatal("nonbinary tail")
		}
	}
	var p *HopPlan
	if p.Mul4(nil, nil, nil) != ErrShape || (&HopPlan{}).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("empty")
	}
}
