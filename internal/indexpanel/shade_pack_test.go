//go:build !armprobe

package indexpanel

import (
	"encoding/binary"
	"math/rand/v2"
	"slices"
	"testing"
)

// Reconstruct physical line references from the serialized scan. This
// includes partial lines shared between tables and all appended IDs.
func shadeTraceWeight(p *RelayPlan, middle bool) shadeWeights {
	d := p.data
	var w shadeWeights
	g, n := p.Groups(), 1+int(d[0]&15)
	start := relayHeader + n*relayMeta
	for i := range n {
		h := relayHeader + relayMeta*i
		start += (9+int(d[h+1]))*((int(d[h])+7)/8) + 2*int(d[h+3])
	}
	start = (start + 3) &^ 3
	for i, v := range d[start : start+g*p.m] {
		j := i % g
		addr := j*int(binary.LittleEndian.Uint16(d[2:])) + int(v)
		if middle && j >= 5 {
			addr += (1 + int(d[0]>>4)) * 32
		}
		w[addr/4]++
	}
	return w
}

func TestShadeOrders(t *testing.T) {
	rng := rand.New(rand.NewPCG(76, 16))
	var gains [4]int
	var appended, events, shifted bool
	for trial := range 96 {
		g := trial%16 + 1
		n := g
		m := 257 + rng.IntN(1800)
		if trial == 88 {
			m = 65536
		}
		a, b := make([]int8, 128*m), make([]int8, 512)
		for i := range b {
			b[i] = []int8{-128, 127, int8(rng.Uint32()), int8(rng.Uint32())}[i%4]
		}
		var s relayBuild
		s.drop = -1
		if g < 16 && trial >= 16 {
			n++
			s.drop = g
		}
		for j := range n {
			size := 180 + rng.IntN(77)
			if j == g {
				size = 19
			} else if trial < 16 {
				size = 256
			} else if trial%5 == 0 && j%3 == 0 {
				size = 1 + rng.IntN(7)
			}
			x := peelTable{terms: make([]peelMask, size), code: make([]byte, m)}
			for key := range size {
				x.terms[key][j/4] = uint32(key) << (8 * (j % 4))
			}
			for row := range m {
				v := rng.IntN(size)
				if row < size {
					v = row
				} else if j == g && row%3 != 0 {
					v = 0
				} else if row%5 > 0 {
					v = (j*73 + v%4) % size
				}
				x.code[row] = byte(v)
				for bit := range 8 {
					a[row*128+j*8+bit] = int8(v >> bit & 1)
				}
			}
			s.groups[j] = x
		}
		if g != n {
			s.allocate(n, make([]peelMask, m), RelayProfit)
		}
		p, err := s.emit(n, m, 128)
		if err != nil || p.Groups() != g {
			t.Fatal("base", trial, err)
		}
		for i := range g {
			h := relayHeader + i*relayMeta
			shifted = shifted || p.data[h+2] != 0
			appended = appended || p.data[h+3] != 0
		}
		events = events || s.events != 0
		want := relayDirect(a, b, m, 128)
		for _, middle := range []bool{false, true} {
			if middle && g != 9 {
				continue
			}
			ranked := *p
			ranked.data = slices.Clone(p.data)
			shadeOrder(&ranked, ShadeRank, middle)
			base := shadeTraceWeight(&ranked, middle)
			if g == 9 {
				other := *p
				other.data = slices.Clone(p.data)
				gapOrder(&other)
				if !slices.Equal(other.data, ranked.data) {
					t.Fatal("rank drift")
				}
			}
			var first uint32
			for mode := ShadeRank; mode <= ShadeTwice; mode++ {
				cp := *p
				cp.data = slices.Clone(p.data)
				gain := shadeOrder(&cp, mode, middle)
				if cp.Bytes() != p.Bytes() || cp.WorkLen4() != p.WorkLen4() {
					t.Fatal("growth")
				}
				var h int
				origin := &base
				var unranked shadeWeights
				switch mode {
				case ShadeOne, ShadeTwo, ShadeThree, ShadeFour:
					h = int(mode)
					if gain > 0 {
						gains[h-1]++
					}
				case ShadeRawTwo:
					h = 2
					unranked = shadeTraceWeight(p, middle)
					origin = &unranked
				case ShadeTwice:
					h = 2
					if gain < first {
						t.Fatal("second pass", trial, first, gain)
					}
				}
				if mode == ShadeTwo {
					first = gain
				}
				if h > 0 {
					w := shadeTraceWeight(&cp, middle)
					if shadeLoss(origin, h) != shadeLoss(&w, h)+gain {
						t.Fatal("unmarked mass", trial, mode, gain)
					}
				}
				check := func(product interface {
					Mul4([]int32, []int8, []uint32) error
				}) {
					t.Helper()
					dst := make([]int32, 4*m+2)
					work := make([]uint32, p.WorkLen4()+2)
					dst[0], dst[4*m+1], work[0], work[len(work)-1] = -76, 76, 55, 56
					if err := product.Mul4(dst[1:4*m+1], b, work[1:]); err != nil || !slices.Equal(dst[1:4*m+1], want) {
						t.Fatal("output", trial, middle, mode, err)
					}
					if dst[0] != -76 || dst[4*m+1] != 76 || work[0] != 55 || work[len(work)-1] != 56 {
						t.Fatal("guard", trial, mode)
					}
				}
				if !middle {
					check(&cp)
				}
				if g == 9 {
					plan, err := nineConvert(&cp, NinePipe)
					if err != nil {
						t.Fatal(err)
					}
					place := GapFront
					if middle {
						place = GapMiddle
					}
					out, err := gapConvert(plan, place)
					if err != nil {
						t.Fatal(err)
					}
					check(out)
				}
			}
		}
	}
	if !events || !appended || !shifted || slices.Min(gains[:]) == 0 {
		t.Fatal("missing case", events, appended, shifted, gains)
	}
}

// Exercise the two public construction routes, including the 65536
// count and fully occupied tables.
func TestShadeEntryPoints(t *testing.T) {
	const m, k = 1021, 128
	a := make([]int8, m*k)
	rng := rand.New(rand.NewPCG(76, 128))
	for row := range m {
		for j := range 9 {
			v := row
			if row >= 256 {
				v = rng.IntN(256)
			}
			if row == 256 {
				v = j % 2
			}
			for bit := range 8 {
				a[row*128+16+8*j+bit] = int8(v >> bit & 1)
			}
		}
		if row < 31 {
			a[row*128+88] = 1
		}
	}
	left := slices.Clone(a)
	b := make([]int8, 512)
	for j := range b {
		b[j] = int8(rng.Uint32())
	}
	want := relayDirect(a, b, m, k)
	for mode := ShadeRank; mode <= ShadeTwice; mode++ {
		p, err := PackShadeRelay(a, m, k, 16, mode)
		if err != nil || p.Groups() != 9 {
			t.Fatal(mode, err)
		}
		out := make([]int32, 4*m)
		work := make([]uint32, p.WorkLen4()+1)
		if p.Mul4(out, b, work) != nil || !slices.Equal(out, want) {
			t.Fatal("compact", mode)
		}
		x, err := PackShade(a, m, k, 16, mode)
		if err != nil || x.WorkLen4() != p.WorkLen4() {
			t.Fatal(mode, err)
		}
		clear(out)
		if x.Mul4(out, b, work[1:]) != nil || !slices.Equal(out, want) {
			t.Fatal("wide", mode)
		}
		if !slices.Equal(a, left) {
			t.Fatal("source changed")
		}
	}
	if _, err := PackShade(nil, 0, k, 0, ShadeTwo); err != ErrShape {
		t.Fatal("empty")
	}
	if _, err := PackShade(a, m, k, 0, ShadeTwice+1); err != ErrShape {
		t.Fatal("bad gap mode")
	}
	if _, err := PackShadeRelay(a, m, k, 0, ShadeTwice+1); err != ErrShape {
		t.Fatal("bad compact mode")
	}
	if _, err := PackShadeRelay(a, m, k, k, ShadeTwo); err != ErrShape {
		t.Fatal("bad start")
	}
	if _, err := PackShade(make([]int8, k), 1, k, 0, ShadeTwo); err != ErrShape {
		t.Fatal("group count")
	}
	for _, rows := range []int{1, 65536} {
		x, err := PackShadeRelay(make([]int8, rows*k), rows, k, 0, ShadeTwo)
		if err != nil || x.Groups() != 1 {
			t.Fatal("single table", err)
		}
		y := make([]int32, 4*rows)
		for i := range y {
			y[i] = 1
		}
		if x.Mul4(y, b, make([]uint32, x.WorkLen4())) != nil || slices.Max(y) != 0 || slices.Min(y) != 0 {
			t.Fatal("all zero")
		}
	}
}
